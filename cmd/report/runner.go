package report

import (
	"context"
	"fmt"
	"io"
	"time"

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

	// Both the lookup and the report measure the age of the clusters at this time.
	now := time.Now().UTC()

	if r.flag.OwnerEmailDomain != "" {
		lookup, err := slack.NewLookup(slack.LookupConfig{Token: r.flag.SlackLookupToken})
		if err != nil {
			return microerror.Mask(err)
		}

		var lookupErr error
		owners, lookupErr = lookupOwners(clusters, owners, r.flag.OwnerEmailDomain, now, lookup)
		if lookupErr != nil {
			errors = append(errors, lookupErr)
		}
	}

	report, err := report.Render(clusters, errors, owners, now)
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

// lookupOwners extends the explicit owners by the members found in Slack. A
// failed lookup must not stop the report: the clusters are listed anyway. So the
// owners found so far are returned together with an error that belongs into the
// message.
func lookupOwners(clusters []cortex.Cluster, explicit map[string]string, domain string, now time.Time, lookup *slack.Lookup) (map[string]string, error) {
	byHandle := func(handle string) (string, error) {
		return lookup.FindByHandle(handle, domain)
	}

	owners, err := report.ResolveOwners(clusters, explicit, domain, now, lookup.LookupByEmail, byHandle)
	if err != nil {
		return owners, fmt.Errorf("could not look up the owners in Slack, mentions may be missing: %w", err)
	}

	return owners, nil
}
