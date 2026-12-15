// Package report handles the rendering of the
// HTML report that is then sent out via Slack.
package report

import (
	"bytes"
	"embed"
	"fmt"
	"log"
	"regexp"
	"sort"
	"strings"
	"text/template"
	"time"

	"github.com/giantswarm/microerror"

	"github.com/giantswarm/resource-police/pkg/cortex"
)

//go:embed template.gotmpl
var f embed.FS

// namespacePrefix is the prefix of the namespaces that hold the clusters of an
// organization. A personal organization is named after its owner.
const namespacePrefix = "org-"

var (
	slackUserIDPattern = regexp.MustCompile(`^[UW][A-Z0-9]{8,}$`)
	ownerNamePattern   = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]*[a-z0-9])?$`)
)

// ParseOwners parses a comma separated list of "name=SLACKUSERID" pairs, for
// example "alice=U01ABCDEF,bob=U02GHIJKL". The name is the owner's
// organization name without the "org-" prefix.
func ParseOwners(s string) (map[string]string, error) {
	owners := map[string]string{}

	for _, pair := range strings.Split(s, ",") {
		pair = strings.TrimSpace(pair)
		if pair == "" {
			continue
		}

		name, id, ok := strings.Cut(pair, "=")
		name = strings.ToLower(strings.TrimSpace(name))
		id = strings.TrimSpace(id)
		if !ok || !ownerNamePattern.MatchString(name) || strings.HasPrefix(name, namespacePrefix) || !slackUserIDPattern.MatchString(id) {
			return nil, microerror.Maskf(invalidOwnersError, "%q is not a valid name=SLACKUSERID pair", pair)
		}

		if _, exists := owners[name]; exists {
			return nil, microerror.Maskf(invalidOwnersError, "%q is listed more than once", name)
		}

		owners[name] = id
	}

	return owners, nil
}

// ownerName returns the name of the owner of a cluster: the name of its
// "org-<name>" namespace without the prefix, in lowercase. It is empty if the
// cluster is not in a personal-looking organization namespace.
func ownerName(c cortex.Cluster) string {
	name, ok := strings.CutPrefix(c.NamespaceDescription, namespacePrefix)
	if !ok {
		return ""
	}
	name = strings.ToLower(name)
	if !ownerNamePattern.MatchString(name) {
		return ""
	}
	return name
}

// isOlderThanThreeDays tells if a cluster is listed under "Please delete these!".
func isOlderThanThreeDays(c cortex.Cluster, now time.Time) bool {
	return now.Sub(c.FirstTimestamp) > 3*24*time.Hour
}

// EmailLookup returns the Slack user ID of the member with the given email
// address. The second result tells if the address belongs to a member at all:
// a deactivated member is known but has no ID. For an unknown address the ID is
// empty and the result is false.
type EmailLookup func(email string) (string, bool, error)

// HandleLookup returns the Slack user ID of the one member whose username,
// display name or real name equals the handle, or an empty string if there is
// no such member or the handle is ambiguous.
type HandleLookup func(handle string) (string, error)

// ResolveOwners returns the explicit owners extended by the owners found for
// every organization that has a cluster older than three days at the time now.
// Pass the same time to Render, so both agree which clusters are listed under
// "Please delete these!". The owner is
// the member with the email address "<name>@<domain>". If that address is
// unknown, the handle lookup is tried with the name, unless it is nil. A
// deactivated member found by email address is not looked up by name, so the
// organization is listed without a mention. An explicit entry always wins and
// is not looked up. Names without a Slack user are left out. A failure of the
// email lookup stops the resolution, because it affects every later lookup as
// well. A failure of the handle lookup only ends the handle lookups, since the
// email lookups may still work. The owners found so far are returned together
// with the errors.
func ResolveOwners(clusters []cortex.Cluster, explicit map[string]string, domain string, now time.Time, lookup EmailLookup, byHandle HandleLookup) (map[string]string, error) {
	owners := make(map[string]string, len(explicit))
	for name, id := range explicit {
		owners[name] = id
	}

	seen := map[string]bool{}
	var names []string
	for _, c := range clusters {
		name := ownerName(c)
		if name == "" || seen[name] || !isOlderThanThreeDays(c, now) {
			continue
		}
		seen[name] = true
		if _, ok := owners[name]; !ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)

	var handleErr error
	for _, name := range names {
		id, known, err := lookup(name + "@" + domain)
		if err != nil {
			if handleErr != nil {
				// One line, because the error ends up in a bullet of the report.
				return owners, fmt.Errorf("%w; %w", handleErr, microerror.Mask(err))
			}
			return owners, microerror.Mask(err)
		}
		if !known && byHandle != nil {
			id, err = byHandle(name)
			if err != nil {
				handleErr = microerror.Mask(err)
				byHandle = nil
				continue
			}
		}
		if id == "" {
			switch {
			case known:
				log.Printf("The Slack member of the organization %s is deactivated or a guest, it is listed without a mention", name)
			case handleErr != nil:
				log.Printf("No Slack user has the email address of the organization %s and the lookup by name was skipped after a failure, it is listed without a mention", name)
			default:
				log.Printf("No Slack user found for the organization %s, it is listed without a mention", name)
			}
			continue
		}
		owners[name] = id
	}

	return owners, handleErr
}

type TemplateData struct {
	Clusters3Days  []cortex.Cluster
	Clusters1Day   []cortex.Cluster
	Clusters3Hours []cortex.Cluster
	ClustersRest   []cortex.Cluster
	Errors         []error
}

// Render renders the report. Clusters older than three days are followed by a
// mention of their owner, if the owners map has an entry for the name of the
// cluster's "org-<name>" namespace. The age of a cluster is measured at now.
func Render(clusters []cortex.Cluster, errors []error, owners map[string]string, now time.Time) (string, error) {
	log.Println("Rendering report")

	reportTemplate, _ := f.ReadFile("template.gotmpl")

	funcs := template.FuncMap{
		"owner": func(c cortex.Cluster) string {
			return owners[ownerName(c)]
		},
	}

	t := template.Must(template.New("report-template").Funcs(funcs).Parse(string(reportTemplate)))

	myData := TemplateData{
		Errors: errors,
	}

	// Sort by provider, then by installation name
	sort.SliceStable(clusters, func(i, j int) bool {
		if clusters[i].Provider != clusters[j].Provider {
			return clusters[i].Provider < clusters[j].Provider
		}
		return clusters[i].Installation < clusters[j].Installation
	})

	// Group clusters by age
	// (more than 3 days, more than 1 day, more than 3 hours, rest).
	for i := 0; i < len(clusters); i++ {
		switch age := now.Sub(clusters[i].FirstTimestamp); {
		case isOlderThanThreeDays(clusters[i], now):
			myData.Clusters3Days = append(myData.Clusters3Days, clusters[i])
		case age > 24*time.Hour:
			myData.Clusters1Day = append(myData.Clusters1Day, clusters[i])
		case age > 3*time.Hour:
			myData.Clusters3Hours = append(myData.Clusters3Hours, clusters[i])
		default:
			myData.ClustersRest = append(myData.ClustersRest, clusters[i])
		}
	}

	var renderedReport bytes.Buffer
	err := t.Execute(&renderedReport, myData)
	if err != nil {
		return "", microerror.Mask(err)
	}

	log.Println("Report has been rendered")

	return strings.TrimSpace(renderedReport.String()) + "\n", nil
}
