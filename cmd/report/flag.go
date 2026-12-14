package report

import (
	"os"

	"github.com/giantswarm/microerror"
	"github.com/spf13/cobra"

	"github.com/giantswarm/resource-police/internal/env"
	"github.com/giantswarm/resource-police/pkg/report"
)

const (
	flagDryRun = "dryrun"

	flagSlackWebhookEndpoint = "slack.webhook.endpoint"

	flagOwners = "owners"

	flagCortexEndpoint = "cortex.endpoint.url"
	flagCortexUsername = "cortex.username"
	flagCortexPassword = "cortex.password"
)

type flag struct {
	DryRun bool

	SlackWebhookEndpoint string
	Owners               string

	CortexEndpoint string
	CortexUsername string
	CortexPassword string
}

func (f *flag) Init(cmd *cobra.Command) {
	cmd.Flags().BoolVar(&f.DryRun, flagDryRun, false, "Set this to print the report to STDOUT and avoid sending it to Slack")
	cmd.Flags().StringVar(&f.SlackWebhookEndpoint, flagSlackWebhookEndpoint, os.Getenv(env.SlackWebhookEndpoint), "Slack Webhook endpoint for posting messages into channel")
	cmd.Flags().StringVar(&f.Owners, flagOwners, os.Getenv(env.OwnerSlackIDs), "Comma separated name=SLACKUSERID pairs. Clusters older than three days in the namespace org-<name> are reported with a mention of that user")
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
