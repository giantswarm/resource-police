package report

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/giantswarm/resource-police/pkg/cortex"
	"github.com/giantswarm/resource-police/pkg/report"
	"github.com/giantswarm/resource-police/pkg/slack"
)

func Test_lookupOwners_FailureDoesNotStopTheReport(t *testing.T) {
	// Slack rejects every request, like it does for a revoked token.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":false,"error":"invalid_auth"}`))
	}))
	defer server.Close()

	lookup, err := slack.NewLookup(slack.LookupConfig{Token: testToken, BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC()
	old := now.Add(-5 * 24 * time.Hour)
	clusters := []cortex.Cluster{
		{Provider: "aws", Installation: "ginger", NamespaceDescription: "org-alice", ID: "abc12", FirstTimestamp: old},
		{Provider: "aws", Installation: "ginger", NamespaceDescription: "org-bob", ID: "def34", FirstTimestamp: old},
	}

	owners, lookupErr := lookupOwners(clusters, map[string]string{"bob": "U02GHIJKL"}, testDomain, now, lookup)
	if lookupErr == nil {
		t.Fatal("expected an error, got nil")
	}
	if owners["bob"] != "U02GHIJKL" {
		t.Fatalf("expected the explicit owner to be kept, got %v", owners)
	}

	// The caller adds the error to the report and renders it anyway.
	rendered, err := report.Render(clusters, []error{lookupErr}, owners, now)
	if err != nil {
		t.Fatalf("expected err to be nil, got %s", err)
	}
	for _, expected := range []string{"`org-alice` / `abc12`\n", "`org-bob` / `def34` - <@U02GHIJKL>", "could not look up the owners in Slack"} {
		if !strings.Contains(rendered, expected) {
			t.Fatalf("expected the report to contain %q, got:\n%s", expected, rendered)
		}
	}
}
