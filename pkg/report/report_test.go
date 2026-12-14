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
	testOrgAlice     = "org-alice"
	testBobName      = "bob"
	testBobID        = "U02GHIJKL"
	testBobEmail     = "bob@example.com"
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
					NamespaceDescription: testOrgAlice,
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
					NamespaceDescription: testOrgAlice,
				},
			},
			errors:     []error{},
			owners:     map[string]string{testOwnerName: testOwnerID, testBobName: testBobID},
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
			expected: map[string]string{testOwnerName: testOwnerID, testBobName: "W02GHIJKL"},
		},
		{name: "Same name twice", input: "alice=U01ABCDEF,alice=U02GHIJKL", expectError: true},
		{name: "Same name twice in different case", input: "Alice=U01ABCDEF,alice=U02GHIJKL", expectError: true},
		{name: "Truncated Slack user ID", input: "alice=U01", expectError: true},
		{name: "Name with the org- prefix", input: "org-alice=U01ABCDEF", expectError: true},
		{name: "Name with a space", input: "ali ce=U01ABCDEF", expectError: true},
		{name: "No separator", input: testOwnerName, expectError: true},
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

func Test_ResolveOwners(t *testing.T) {
	old := time.Now().UTC().Add(-5 * 24 * time.Hour)
	young := time.Now().UTC().Add(-2 * 24 * time.Hour)

	clusters := []cortex.Cluster{
		{ID: "a1", NamespaceDescription: testOrgAlice, FirstTimestamp: old},
		{ID: "a2", NamespaceDescription: testOrgAlice, FirstTimestamp: old},
		{ID: "b1", NamespaceDescription: "org-Bob", FirstTimestamp: old},
		{ID: "c1", NamespaceDescription: "org-carol", FirstTimestamp: old},
		{ID: "d1", NamespaceDescription: "org-dave", FirstTimestamp: young},
		{ID: "e1", NamespaceDescription: "org-erin", FirstTimestamp: old},
		{ID: "f1", NamespaceDescription: testOwnerName, FirstTimestamp: old},
		{ID: "g1", NamespaceDescription: "org-with space", FirstTimestamp: old},
	}

	directory := map[string]string{
		"alice@example.com": testOwnerID,
		testBobEmail:        testBobID,
		"erin@example.com":  "U03MNOPQR",
	}

	t.Run("Looks up each organization older than three days once", func(t *testing.T) {
		var asked []string
		lookup := func(email string) (string, error) {
			asked = append(asked, email)
			return directory[email], nil
		}

		owners, err := ResolveOwners(clusters, map[string]string{"erin": "U09EXPLICIT"}, "example.com", lookup)
		if err != nil {
			t.Fatalf("expected err to be nil, got %s", err)
		}

		expectedOwners := map[string]string{testOwnerName: testOwnerID, testBobName: testBobID, "erin": "U09EXPLICIT"}
		if diff := cmp.Diff(expectedOwners, owners); diff != "" {
			t.Fatalf("owners differ (-want +got):\n%s", diff)
		}

		// dave is too young, erin is listed explicitly, and the last two are no organizations
		expectedAsked := []string{"alice@example.com", testBobEmail, "carol@example.com"}
		if diff := cmp.Diff(expectedAsked, asked); diff != "" {
			t.Fatalf("lookups differ (-want +got):\n%s", diff)
		}
	})

	// The organizations are looked up in sorted order: alice, bob, carol.
	t.Run("Stops at the first failure and keeps what it found", func(t *testing.T) {
		calls := 0
		lookup := func(email string) (string, error) {
			calls++
			if email == testBobEmail {
				return "", errors.New("invalid_auth")
			}
			return directory[email], nil
		}

		owners, err := ResolveOwners(clusters, nil, "example.com", lookup)
		if err == nil {
			t.Fatal("expected an error, got nil")
		}
		if calls != 2 {
			t.Fatalf("expected the lookup to stop after 2 calls, got %d", calls)
		}
		if diff := cmp.Diff(map[string]string{testOwnerName: testOwnerID}, owners); diff != "" {
			t.Fatalf("owners differ (-want +got):\n%s", diff)
		}
	})

	t.Run("The explicit owners are not changed", func(t *testing.T) {
		explicit := map[string]string{"zed": "U04STUVWX"}
		_, err := ResolveOwners(clusters, explicit, "example.com", func(email string) (string, error) { return directory[email], nil })
		if err != nil {
			t.Fatal(err)
		}
		if len(explicit) != 1 {
			t.Fatalf("explicit owners were modified: %v", explicit)
		}
	})
}
