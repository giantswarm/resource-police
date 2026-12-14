// Package report handles the rendering of the
// HTML report that is then sent out via Slack.
package report

import (
	"bytes"
	"embed"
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

type TemplateData struct {
	Clusters3Days  []cortex.Cluster
	Clusters1Day   []cortex.Cluster
	Clusters3Hours []cortex.Cluster
	ClustersRest   []cortex.Cluster
	Errors         []error
}

// Render renders the report. Clusters older than three days are followed by a
// mention of their owner, if the owners map has an entry for the name of the
// cluster's "org-<name>" namespace.
func Render(clusters []cortex.Cluster, errors []error, owners map[string]string) (string, error) {
	log.Println("Rendering report")

	reportTemplate, _ := f.ReadFile("template.gotmpl")

	funcs := template.FuncMap{
		"owner": func(c cortex.Cluster) string {
			name, ok := strings.CutPrefix(c.NamespaceDescription, namespacePrefix)
			if !ok {
				return ""
			}
			return owners[strings.ToLower(name)]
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
	now := time.Now().UTC()
	for i := 0; i < len(clusters); i++ {
		switch age := now.Sub(clusters[i].FirstTimestamp); {
		case age > 3*24*time.Hour:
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
