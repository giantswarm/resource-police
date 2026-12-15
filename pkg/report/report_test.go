package report

import (
	"embed"
	"errors"
	"strings"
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
	testErinID       = "U03MNOPQR"
	testErinName     = "erin"
	testDanaName     = "dana"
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
			report, err := Render(tt.clusters, tt.errors, tt.owners, time.Now().UTC())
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
		"erin@example.com":  testErinID,
	}

	t.Run("Looks up each organization older than three days once", func(t *testing.T) {
		var asked []string
		lookup := func(email string) (string, bool, error) {
			asked = append(asked, email)
			id := directory[email]
			return id, id != "", nil
		}

		owners, err := ResolveOwners(clusters, map[string]string{testErinName: "U09EXPLICIT"}, "example.com", time.Now().UTC(), lookup, nil)
		if err != nil {
			t.Fatalf("expected err to be nil, got %s", err)
		}

		expectedOwners := map[string]string{testOwnerName: testOwnerID, testBobName: testBobID, testErinName: "U09EXPLICIT"}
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
		lookup := func(email string) (string, bool, error) {
			calls++
			if email == testBobEmail {
				return "", false, errors.New("invalid_auth")
			}
			id := directory[email]
			return id, id != "", nil
		}

		owners, err := ResolveOwners(clusters, nil, "example.com", time.Now().UTC(), lookup, nil)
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

	t.Run("The age of a cluster is measured at the given time", func(t *testing.T) {
		var asked []string
		lookup := func(email string) (string, bool, error) {
			asked = append(asked, email)
			return "", false, nil
		}

		// dave is two days old now, and four days old two days later.
		later := time.Now().UTC().Add(2 * 24 * time.Hour)
		_, err := ResolveOwners(clusters[4:5], nil, "example.com", later, lookup, nil)
		if err != nil {
			t.Fatal(err)
		}
		if diff := cmp.Diff([]string{"dave@example.com"}, asked); diff != "" {
			t.Fatalf("lookups differ (-want +got):\n%s", diff)
		}
	})

	t.Run("The explicit owners are not changed", func(t *testing.T) {
		explicit := map[string]string{"zed": "U04STUVWX"}
		_, err := ResolveOwners(clusters, explicit, "example.com", time.Now().UTC(), func(email string) (string, bool, error) { id := directory[email]; return id, id != "", nil }, nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(explicit) != 1 {
			t.Fatalf("explicit owners were modified: %v", explicit)
		}
	})
}

func Test_ResolveOwners_Handle(t *testing.T) {
	old := time.Now().UTC().Add(-5 * 24 * time.Hour)

	clusters := []cortex.Cluster{
		{ID: "a1", NamespaceDescription: "org-" + testOwnerName, FirstTimestamp: old},
		{ID: "z1", NamespaceDescription: "org-" + testDanaName, FirstTimestamp: old},
		{ID: "n1", NamespaceDescription: "org-nobody", FirstTimestamp: old},
		{ID: "e1", NamespaceDescription: "org-" + testErinName, FirstTimestamp: old},
		{ID: "m1", NamespaceDescription: "org-max", FirstTimestamp: old},
		{ID: "s1", NamespaceDescription: "org-sam", FirstTimestamp: old},
	}

	// max has left, so the address is known but has no ID. sam is found by email address.
	email := func(address string) (string, bool, error) {
		switch address {
		case testOwnerName + "@example.com":
			return testOwnerID, true, nil
		case "max@example.com":
			return "", true, nil
		case "sam@example.com":
			return testBobID, true, nil
		}
		return "", false, nil
	}
	handles := map[string]string{testOwnerName: "U09WRONG", testDanaName: "U12DANAAA", "max": "U13OTHERR"}

	t.Run("The handle is only tried when the email address is unknown", func(t *testing.T) {
		var asked []string
		byHandle := func(handle string) (string, error) {
			asked = append(asked, handle)
			return handles[handle], nil
		}

		owners, err := ResolveOwners(clusters, map[string]string{testErinName: testErinID}, "example.com", time.Now().UTC(), email, byHandle)
		if err != nil {
			t.Fatalf("expected err to be nil, got %s", err)
		}

		expected := map[string]string{testOwnerName: testOwnerID, testDanaName: "U12DANAAA", testErinName: testErinID, "sam": testBobID}
		if diff := cmp.Diff(expected, owners); diff != "" {
			t.Fatalf("owners differ (-want +got):\n%s", diff)
		}
		// A deactivated member (max) is not looked up by name, and an entry of owners (erin) is not looked up at all.
		if diff := cmp.Diff([]string{testDanaName, "nobody"}, asked); diff != "" {
			t.Fatalf("handles differ (-want +got):\n%s", diff)
		}
	})

	t.Run("An email failure after a handle failure returns both errors", func(t *testing.T) {
		failing := func(address string) (string, bool, error) {
			if address == "sam@example.com" {
				return "", false, errors.New("ratelimited")
			}
			return email(address)
		}
		byHandle := func(handle string) (string, error) { return "", errors.New("missing_scope") }

		_, err := ResolveOwners(clusters, nil, "example.com", time.Now().UTC(), failing, byHandle)
		if err == nil || !strings.Contains(err.Error(), "missing_scope") || !strings.Contains(err.Error(), "ratelimited") {
			t.Fatalf("expected both errors, got %v", err)
		}
		if strings.Contains(err.Error(), "\n") {
			t.Fatalf("expected the errors on one line, got %q", err)
		}
	})

	t.Run("A failure of the handle lookup does not stop the email lookups", func(t *testing.T) {
		handleCalls := 0
		byHandle := func(handle string) (string, error) {
			handleCalls++
			return "", errors.New("missing_scope")
		}

		owners, err := ResolveOwners(clusters, nil, "example.com", time.Now().UTC(), email, byHandle)
		if err == nil {
			t.Fatal("expected an error, got nil")
		}
		if handleCalls != 1 {
			t.Fatalf("expected the handle lookup to stop after 1 call, got %d", handleCalls)
		}
		// sam sorts after the failing names and is still found by email address.
		if diff := cmp.Diff(map[string]string{testOwnerName: testOwnerID, "sam": testBobID}, owners); diff != "" {
			t.Fatalf("owners differ (-want +got):\n%s", diff)
		}
	})
}
