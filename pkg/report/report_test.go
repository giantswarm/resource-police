package report

import (
	"embed"
	"errors"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/giantswarm/resource-police/pkg/cortex"
)

//go:embed golden/*
var fs embed.FS

const (
	testProvider     = "aws"
	testInstallation = "ginger"
	testOwnerName    = "alice"
	testOwnerID      = "U01ABCDEF"
)

func Test_RenderReport(t *testing.T) {
	tests := []struct {
		name       string
		clusters   []cortex.Cluster
		errors     []error
		owners     map[string]string
		goldenFile string
	}{
		{
			name: "Success",
			clusters: []cortex.Cluster{
				// 2 hours old cluster
				{
					Installation:         "foobar",
					ID:                   "r72ux",
					Provider:             "openstack",
					FirstTimestamp:       time.Now().UTC().Add(-2 * time.Hour),
					NamespaceDescription: "mynamespace1",
				},
				// 4 hours old cluster
				{
					Installation:         "gaia",
					ID:                   "def34",
					Provider:             testProvider,
					FirstTimestamp:       time.Now().UTC().Add(-4 * time.Hour),
					NamespaceDescription: "mynamespace2",
				},
				// 2 days old cluster
				{
					Installation:         "blah",
					ID:                   "t2ayx",
					Provider:             "azure",
					FirstTimestamp:       time.Now().UTC().Add(-2 * 24 * time.Hour),
					NamespaceDescription: "mynamespace3",
				},
				// 5 days old cluster
				{
					Installation:         testInstallation,
					ID:                   "abc12",
					Provider:             testProvider,
					FirstTimestamp:       time.Now().UTC().Add(-5 * 24 * time.Hour),
					NamespaceDescription: "<unknown>",
				},
			},
			errors:     []error{errors.New("First error"), errors.New("Second error")},
			goldenFile: "success.golden",
		},
		{
			name: "Owners are mentioned for clusters older than three days only",
			clusters: []cortex.Cluster{
				// 5 days old cluster in a personal organization
				{
					Installation:         testInstallation,
					ID:                   "abc12",
					Provider:             testProvider,
					FirstTimestamp:       time.Now().UTC().Add(-5 * 24 * time.Hour),
					NamespaceDescription: "org-alice",
				},
				// 4 days old cluster, the organization name differs in case
				{
					Installation:         testInstallation,
					ID:                   "def34",
					Provider:             testProvider,
					FirstTimestamp:       time.Now().UTC().Add(-4 * 24 * time.Hour),
					NamespaceDescription: "org-Bob",
				},
				// 5 days old cluster in an organization without an owner entry
				{
					Installation:         testInstallation,
					ID:                   "ghi56",
					Provider:             testProvider,
					FirstTimestamp:       time.Now().UTC().Add(-5 * 24 * time.Hour),
					NamespaceDescription: "org-carol",
				},
				// 5 days old cluster in a namespace that is no organization
				{
					Installation:         testInstallation,
					ID:                   "jkl78",
					Provider:             testProvider,
					FirstTimestamp:       time.Now().UTC().Add(-5 * 24 * time.Hour),
					NamespaceDescription: testOwnerName,
				},
				// 2 days old cluster of an owner, no mention yet
				{
					Installation:         testInstallation,
					ID:                   "mno90",
					Provider:             testProvider,
					FirstTimestamp:       time.Now().UTC().Add(-2 * 24 * time.Hour),
					NamespaceDescription: "org-alice",
				},
			},
			errors:     []error{},
			owners:     map[string]string{testOwnerName: testOwnerID, "bob": "U02GHIJKL"},
			goldenFile: "owners.golden",
		},
		{
			name:       "Errors-only",
			clusters:   []cortex.Cluster{},
			errors:     []error{errors.New("nothing but failure")},
			goldenFile: "error.golden",
		},
		{
			name:       "Success and no leftover clusters",
			clusters:   []cortex.Cluster{},
			errors:     []error{},
			goldenFile: "success-all-good.golden",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			expectedBytes, err := fs.ReadFile("golden/" + tt.goldenFile)
			if err != nil {
				t.Fatalf("could not open golden file - %s", err)
			}

			expected := string(expectedBytes)
			report, err := Render(tt.clusters, tt.errors, tt.owners)
			if err != nil {
				t.Fatalf("expected err to be nil, got %s", err)
			}

			if !cmp.Equal(expected, report) {
				t.Fatalf("report doesn't match expected: %s", cmp.Diff(expected, report))
			}
		})
	}
}

func Test_ParseOwners(t *testing.T) {
	tests := []struct {
		name        string
		input       string
		expected    map[string]string
		expectError bool
	}{
		{name: "Empty", input: "", expected: map[string]string{}},
		{name: "One", input: testOwnerName + "=" + testOwnerID, expected: map[string]string{testOwnerName: testOwnerID}},
		{
			name:     "Several with spaces, empty items and upper case",
			input:    " Alice = U01ABCDEF, ,bob=W02GHIJKL,",
			expected: map[string]string{testOwnerName: testOwnerID, "bob": "W02GHIJKL"},
		},
		{name: "Same name twice", input: "alice=U01ABCDEF,alice=U02GHIJKL", expectError: true},
		{name: "Same name twice in different case", input: "Alice=U01ABCDEF,alice=U02GHIJKL", expectError: true},
		{name: "Truncated Slack user ID", input: "alice=U01", expectError: true},
		{name: "Name with the org- prefix", input: "org-alice=U01ABCDEF", expectError: true},
		{name: "Name with a space", input: "ali ce=U01ABCDEF", expectError: true},
		{name: "No separator", input: "alice", expectError: true},
		{name: "No name", input: "=U01ABCDEF", expectError: true},
		{name: "No id", input: "alice=", expectError: true},
		{name: "Not a Slack user ID", input: "alice=@alice", expectError: true},
		{name: "One bad pair among good ones", input: "alice=U01ABCDEF,bob=nope", expectError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			owners, err := ParseOwners(tt.input)
			if tt.expectError {
				if !IsInvalidOwners(err) {
					t.Fatalf("expected invalidOwnersError, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("expected err to be nil, got %s", err)
			}
			if !cmp.Equal(tt.expected, owners) {
				t.Fatalf("owners don't match expected: %s", cmp.Diff(tt.expected, owners))
			}
		})
	}
}
