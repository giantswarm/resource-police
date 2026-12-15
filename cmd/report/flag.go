package report

import (
	"os"
	"regexp"
	"strings"

	"github.com/giantswarm/microerror"
	"github.com/spf13/cobra"

	"github.com/giantswarm/resource-police/internal/env"
	"github.com/giantswarm/resource-police/pkg/report"
)

const (
	flagDryRun = "dryrun"

	flagSlackWebhookEndpoint = "slack.webhook.endpoint"

	flagOwners           = "owners"
	flagOwnerEmailDomain = "owner.email.domain"
	flagSlackLookupToken = "slack.lookup.token"

	flagCortexEndpoint = "cortex.endpoint.url"
	flagCortexUsername = "cortex.username"
	flagCortexPassword = "cortex.password"
)

// emailDomainPattern matches a plain domain name like "example.com".
var emailDomainPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)+$`)

type flag struct {
	DryRun bool

	SlackWebhookEndpoint string
	Owners               string
	OwnerEmailDomain     string
	SlackLookupToken     string

	CortexEndpoint string
	CortexUsername string
	CortexPassword string
}

func (f *flag) Init(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&f.DryRun, flagDryRun, false, "Set this to print the report to STDOUT and avoid posting it to Slack. Owners are still looked up in Slack if --owner.email.domain is set")
	cmd.Flags().StringVar(&f.SlackWebhookEndpoint, flagSlackWebhookEndpoint, os.Getenv(env.SlackWebhookEndpoint), "Slack Webhook endpoint for posting messages into channel")
	cmd.Flags().StringVar(&f.Owners, flagOwners, os.Getenv(env.OwnerSlackIDs), "Comma separated name=SLACKUSERID pairs. Clusters older than three days in the namespace org-<name> are reported with a mention of that user")
	cmd.Flags().StringVar(&f.OwnerEmailDomain, flagOwnerEmailDomain, os.Getenv(env.OwnerEmailDomain), "Email domain of the owners, in lower case. If set, the owner of the org-<name> namespace of a cluster older than three days is looked up in Slack by <name>@<domain>, then by a Slack name equal to <name>. Entries of --owners win over the lookup")
	cmd.Flags().StringVar(&f.SlackLookupToken, flagSlackLookupToken, os.Getenv(env.SlackLookupToken), "Slack token with the users:read.email and users:read scopes, used to look owners up by email address and by name")
	// The default is the token from the environment. Do not print it in --help.
	cmd.Flags().Lookup(flagSlackLookupToken).DefValue = ""
	cmd.Flags().StringVar(&f.CortexEndpoint, flagCortexEndpoint, "https://prometheus-us-central1.grafana.net/api/prom", "Cortex endpoint URL")
	cmd.Flags().StringVar(&f.CortexUsername, flagCortexUsername, os.Getenv(env.CortexUserName), "Cortex user ID")
	cmd.Flags().StringVar(&f.CortexPassword, flagCortexPassword, os.Getenv(env.CortexPassword), "Cortex API token")
}

func (f *flag) Validate() error {
	if f.SlackWebhookEndpoint == "" {
		return microerror.Maskf(invalidFlagError, "--%s or %s environment variable must not be empty", flagSlackWebhookEndpoint, env.SlackWebhookEndpoint)
	}
	if _, err := report.ParseOwners(f.Owners); err != nil {
		return microerror.Maskf(invalidFlagError, "--%s or %s environment variable is invalid: %s", flagOwners, env.OwnerSlackIDs, err)
	}
	if f.OwnerEmailDomain != "" {
		// A token from a secret file or a YAML block scalar often ends in a newline.
		f.SlackLookupToken = strings.TrimSpace(f.SlackLookupToken)
		if !emailDomainPattern.MatchString(f.OwnerEmailDomain) {
			return microerror.Maskf(invalidFlagError, "--%s or %s environment variable must be a domain name like example.com", flagOwnerEmailDomain, env.OwnerEmailDomain)
		}
		if f.SlackLookupToken == "" {
			return microerror.Maskf(invalidFlagError, "--%s or %s environment variable must not be empty when --%s is set", flagSlackLookupToken, env.SlackLookupToken, flagOwnerEmailDomain)
		}
	}
	if f.CortexEndpoint == "" {
		return microerror.Maskf(invalidFlagError, "--%s must not be empty", flagCortexEndpoint)
	}
	if f.CortexUsername == "" {
		return microerror.Maskf(invalidFlagError, "--%s or %s environment variable must not be empty", flagCortexUsername, env.CortexUserName)
	}
	if f.CortexPassword == "" {
		return microerror.Maskf(invalidFlagError, "--%s or %s environment variable must not be empty", flagCortexPassword, env.CortexPassword)
	}

	return nil
}
