package slack

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/giantswarm/microerror"
)

const (
	apiBaseURL = "https://slack.com/api"

	// lookupTimeout bounds a single request to the Slack API.
	lookupTimeout = 10 * time.Second

	// maxRetryAfter is the longest wait after a rate limit that is worth it.
	// Slack names the wait in the Retry-After header. A request is repeated once
	// after a wait of up to this long, a longer wait is returned as an error.
	maxRetryAfter = 10 * time.Second

	// maxResponseSize bounds how much of a Slack API response is read.
	maxResponseSize = 8 << 20

	// membersPageSize is the number of members requested per users.list page.
	membersPageSize = "200"

	// maxMembersPages bounds the number of users.list pages that are read.
	maxMembersPages = 100
)

var userIDPattern = regexp.MustCompile(`^[UW][A-Z0-9]{8,}$`)

type LookupConfig struct {
	// Token is a Slack token with the users:read.email and users:read scopes.
	Token string
	// BaseURL is the URL of the Slack API. It defaults to the real one and is
	// only meant to be changed in tests.
	BaseURL string
}

// member is a member of the Slack workspace.
type member struct {
	ID          string
	Username    string
	DisplayName string
	RealName    string
	Email       string
}

// Lookup finds Slack users by their email address or by their name.
type Lookup struct {
	token   string
	baseURL string
	client  *http.Client
	// sleep waits before a rate limited request is repeated. It is time.Sleep
	// except in tests.
	sleep func(time.Duration)

	// members caches the result of users.list for the lifetime of the Lookup.
	members []member
	loaded  bool
}

func NewLookup(config LookupConfig) (*Lookup, error) {
	if config.Token == "" {
		return nil, microerror.Maskf(invalidConfigError, "%T.Token must not be empty", config)
	}
	if config.BaseURL == "" {
		config.BaseURL = apiBaseURL
	}

	l := &Lookup{
		token:   config.Token,
		baseURL: config.BaseURL,
		client:  &http.Client{Timeout: lookupTimeout},
		sleep:   time.Sleep,
	}

	return l, nil
}

// call posts a form to a method of the Slack API and returns the body of the
// response. The values go into the body, not the URL, so they do not end up in
// access logs. A failure of the HTTP request, like a rate limit, is returned
// as an error. A failure reported by the API itself is not: it is part of the
// body. A request that is rate limited with a short Retry-After is repeated
// once after that wait.
func (l *Lookup) call(method string, form url.Values) ([]byte, error) {
	body, retryAfter, err := l.post(method, form)
	if retryAfter >= 0 && retryAfter <= maxRetryAfter {
		log.Printf("Slack rate limited %s, waiting %s before trying again", method, retryAfter)
		l.sleep(retryAfter)
		body, _, err = l.post(method, form)
	}

	return body, err
}

// post sends one request. If Slack rate limits it and says how long to wait,
// the wait is returned next to the error, otherwise it is -1.
func (l *Lookup) post(method string, form url.Values) ([]byte, time.Duration, error) {
	req, err := http.NewRequest(http.MethodPost, l.baseURL+"/"+method, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, -1, microerror.Mask(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+l.token)

	resp, err := l.client.Do(req)
	if err != nil {
		return nil, -1, microerror.Mask(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests {
		after := resp.Header.Get("Retry-After")
		seconds, err := strconv.Atoi(after)
		if err != nil || seconds < 0 {
			return nil, -1, microerror.Maskf(lookupFailedError, "rate limited by Slack")
		}
		return nil, time.Duration(seconds) * time.Second, microerror.Maskf(lookupFailedError, "rate limited by Slack, retry after %s seconds", after)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, -1, microerror.Maskf(lookupFailedError, "unexpected status %d from Slack", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return nil, -1, microerror.Mask(err)
	}

	return body, -1, nil
}

type lookupResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
	User  struct {
		ID                string `json:"id"`
		Deleted           bool   `json:"deleted"`
		IsRestricted      bool   `json:"is_restricted"`
		IsUltraRestricted bool   `json:"is_ultra_restricted"`
	} `json:"user"`
}

// LookupByEmail returns the ID of the Slack user with the given email address.
// The second result tells if the address belongs to a member at all: a
// deactivated member or a guest is known, but has no ID to mention. If there is no such
// member, the ID is empty and the address is unknown. Any other failure, like
// an invalid token, a missing scope or a rate limit, is returned as an error.
func (l *Lookup) LookupByEmail(email string) (string, bool, error) {
	body, err := l.call("users.lookupByEmail", url.Values{"email": {email}})
	if err != nil {
		return "", false, microerror.Mask(err)
	}

	var result lookupResponse
	err = json.Unmarshal(body, &result)
	if err != nil {
		return "", false, microerror.Mask(err)
	}

	if !result.OK {
		if result.Error == "users_not_found" {
			return "", false, nil
		}
		return "", false, microerror.Maskf(lookupFailedError, "Slack returned the error %q", result.Error)
	}

	if !userIDPattern.MatchString(result.User.ID) {
		return "", false, microerror.Maskf(lookupFailedError, "Slack returned the unexpected user ID %q", result.User.ID)
	}
	if result.User.Deleted || result.User.IsRestricted || result.User.IsUltraRestricted {
		return "", true, nil
	}

	return result.User.ID, true, nil
}

type listResponse struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error"`
	Members []struct {
		ID                string `json:"id"`
		Name              string `json:"name"`
		RealName          string `json:"real_name"`
		Deleted           bool   `json:"deleted"`
		IsBot             bool   `json:"is_bot"`
		IsRestricted      bool   `json:"is_restricted"`
		IsUltraRestricted bool   `json:"is_ultra_restricted"`
		Profile           struct {
			DisplayName string `json:"display_name"`
			RealName    string `json:"real_name"`
			Email       string `json:"email"`
		} `json:"profile"`
	} `json:"members"`
	ResponseMetadata struct {
		NextCursor string `json:"next_cursor"`
	} `json:"response_metadata"`
}

// loadMembers reads all active, human members of the workspace once and
// caches them.
func (l *Lookup) loadMembers() ([]member, error) {
	if l.loaded {
		return l.members, nil
	}

	var members []member
	cursor := ""
	for page := 0; page < maxMembersPages; page++ {
		form := url.Values{"limit": {membersPageSize}}
		if cursor != "" {
			form.Set("cursor", cursor)
		}

		body, err := l.call("users.list", form)
		if err != nil {
			return nil, microerror.Mask(err)
		}

		var result listResponse
		err = json.Unmarshal(body, &result)
		if err != nil {
			return nil, microerror.Mask(err)
		}
		if !result.OK {
			return nil, microerror.Maskf(lookupFailedError, "Slack returned the error %q", result.Error)
		}

		for _, m := range result.Members {
			if m.Deleted || m.IsBot || m.IsRestricted || m.IsUltraRestricted || !userIDPattern.MatchString(m.ID) {
				continue
			}
			realName := m.Profile.RealName
			if realName == "" {
				realName = m.RealName
			}
			members = append(members, member{
				ID:          m.ID,
				Username:    m.Name,
				DisplayName: m.Profile.DisplayName,
				RealName:    realName,
				Email:       m.Profile.Email,
			})
		}

		cursor = result.ResponseMetadata.NextCursor
		if cursor == "" {
			l.members = members
			l.loaded = true
			return members, nil
		}
	}

	return nil, microerror.Maskf(lookupFailedError, "the member list of Slack has more than %d pages", maxMembersPages)
}

// FindByHandle returns the ID of the one active member whose username, display
// name or real name equals the handle, ignoring case, and whose email address
// is in the given domain. Guests, bots and deactivated members are ignored. It
// returns an empty string and no error if there is no such member or if more
// than one member matches. The member list is read once and cached.
func (l *Lookup) FindByHandle(handle, domain string) (string, error) {
	if handle == "" {
		return "", nil
	}

	members, err := l.loadMembers()
	if err != nil {
		return "", microerror.Mask(err)
	}

	handle = strings.ToLower(handle)
	suffix := "@" + strings.ToLower(domain)
	matches := func(field string) bool {
		return field != "" && strings.ToLower(field) == handle
	}

	found := map[string]struct{}{}
	for _, m := range members {
		if !strings.HasSuffix(strings.ToLower(m.Email), suffix) {
			continue
		}
		if matches(m.Username) || matches(m.DisplayName) || matches(m.RealName) {
			found[m.ID] = struct{}{}
		}
	}

	if len(found) > 1 {
		log.Printf("More than one Slack member matches the handle %s, it is listed without a mention", handle)
	}
	if len(found) != 1 {
		return "", nil
	}
	for id := range found {
		return id, nil
	}

	return "", nil
}
