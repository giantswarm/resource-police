package report

import (
	"context"
	"fmt"
	"io"

	"github.com/giantswarm/microerror"
	"github.com/giantswarm/micrologger"
	"github.com/spf13/cobra"

	"github.com/giantswarm/resource-police/pkg/cortex"
	"github.com/giantswarm/resource-police/pkg/report"
	"github.com/giantswarm/resource-police/pkg/slack"
)

type runner struct {
	flag   *flag
	logger micrologger.Logger
	stdout io.Writer
	stderr io.Writer
}

func (r *runner) Run(cmd *cobra.Command, args []string) error {
	ctx := context.Background()

	err := r.flag.Validate()
	if err != nil {
		return microerror.Mask(err)
	}

	err = r.run(ctx, cmd, args)
	if err != nil {
		return microerror.Mask(err)
	}

	return nil
}

func (r *runner) run(ctx context.Context, cmd *cobra.Command, args []string) error {
	var errors []error

	owners, err := report.ParseOwners(r.flag.Owners)
	if err != nil {
		return microerror.Mask(err)
	}

	var clusters []cortex.Cluster
	{
		cortexService, err := cortex.New(cortex.Config{
			URL:      r.flag.CortexEndpoint,
			UserName: r.flag.CortexUsername,
			Password: r.flag.CortexPassword,
		})
		if err != nil {
			return microerror.Mask(err)
		}

		// Fetch the clusters info
		clusters, err = cortexService.QueryClusters()
		if err != nil {
			errors = append(errors, err)
		}
	}

	if r.flag.OwnerEmailDomain != "" {
		lookup, err := slack.NewLookup(slack.LookupConfig{Token: r.flag.SlackLookupToken})
		if err != nil {
			return microerror.Mask(err)
		}

		// A failed lookup must not stop the report. The clusters are
		// listed anyway, and the failure is reported in the message.
		byHandle := func(handle string) (string, error) {
			return lookup.FindByHandle(handle, r.flag.OwnerEmailDomain)
		}
		owners, err = report.ResolveOwners(clusters, owners, r.flag.OwnerEmailDomain, lookup.LookupByEmail, byHandle)
		if err != nil {
			errors = append(errors, fmt.Errorf("could not look up the owners in Slack, mentions may be missing: %w", err))
		}
	}

	report, err := report.Render(clusters, errors, owners)
	if err != nil {
		return microerror.Mask(err)
	}

	if r.flag.DryRun {
		fmt.Printf("\nReport:\n\n")
		fmt.Println(report)
		return nil
	}

	var slackService *slack.Slack
	{
		c := slack.Config{
			Logger: r.logger,

			WebhookEndpoint: r.flag.SlackWebhookEndpoint,
		}

		slackService, err = slack.New(c)
		if err != nil {
			return microerror.Mask(err)
		}
	}

	err = slackService.SendReport(report)
	if err != nil {
		return microerror.Mask(err)
	}

	return nil
}
