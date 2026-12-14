package slack

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/giantswarm/microerror"
)

const (
	lookupEndpoint = "https://slack.com/api/users.lookupByEmail"

	// lookupTimeout bounds a single request to the Slack API.
	lookupTimeout = 10 * time.Second

	// maxResponseSize bounds how much of a Slack API response is read.
	maxResponseSize = 1 << 20
)

var userIDPattern = regexp.MustCompile(`^[UW][A-Z0-9]{8,}$`)

type LookupConfig struct {
	// Token is a Slack token with the users:read.email scope.
	Token string
	// Endpoint is the URL of the users.lookupByEmail method. It defaults to
	// the Slack API and is only meant to be changed in tests.
	Endpoint string
}

// Lookup finds Slack users by their email address.
type Lookup struct {
	token    string
	endpoint string
	client   *http.Client
}

func NewLookup(config LookupConfig) (*Lookup, error) {
	if config.Token == "" {
		return nil, microerror.Maskf(invalidConfigError, "%T.Token must not be empty", config)
	}
	if config.Endpoint == "" {
		config.Endpoint = lookupEndpoint
	}

	l := &Lookup{
		token:    config.Token,
		endpoint: config.Endpoint,
		client:   &http.Client{Timeout: lookupTimeout},
	}

	return l, nil
}

type lookupResponse struct {
	OK    bool   `json:"ok"`
	Error string `json:"error"`
	User  struct {
		ID      string `json:"id"`
		Deleted bool   `json:"deleted"`
	} `json:"user"`
}

// LookupByEmail returns the ID of the Slack user with the given email address.
// It returns an empty string and no error if there is no such user, or if the
// user has been deactivated. Any other failure, like an invalid token, a
// missing scope or a rate limit, is returned as an error.
func (l *Lookup) LookupByEmail(email string) (string, error) {
	// The email address goes into the body, not the URL, so it does not end up in access logs.
	form := url.Values{"email": {email}}

	req, err := http.NewRequest(http.MethodPost, l.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", microerror.Mask(err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Authorization", "Bearer "+l.token)

	resp, err := l.client.Do(req)
	if err != nil {
		return "", microerror.Mask(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests {
		if after := resp.Header.Get("Retry-After"); after != "" {
			return "", microerror.Maskf(lookupFailedError, "rate limited by Slack, retry after %s seconds", after)
		}
		return "", microerror.Maskf(lookupFailedError, "rate limited by Slack")
	}
	if resp.StatusCode != http.StatusOK {
		return "", microerror.Maskf(lookupFailedError, "unexpected status %d from Slack", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseSize))
	if err != nil {
		return "", microerror.Mask(err)
	}

	var result lookupResponse
	err = json.Unmarshal(body, &result)
	if err != nil {
		return "", microerror.Mask(err)
	}

	if !result.OK {
		if result.Error == "users_not_found" {
			return "", nil
		}
		return "", microerror.Maskf(lookupFailedError, "Slack returned the error %q", result.Error)
	}

	if result.User.Deleted {
		return "", nil
	}
	if !userIDPattern.MatchString(result.User.ID) {
		return "", microerror.Maskf(lookupFailedError, "Slack returned the unexpected user ID %q", result.User.ID)
	}

	return result.User.ID, nil
}
