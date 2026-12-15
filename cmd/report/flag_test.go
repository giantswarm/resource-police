package report

import (
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/giantswarm/resource-police/internal/env"
)

const (
	testToken  = "xoxb-test"
	testDomain = "example.com"
)

func Test_Validate_Owners(t *testing.T) {
	tests := []struct {
		name        string
		owners      string
		expectError bool
	}{
		{name: "No owners", owners: ""},
		{name: "Valid owners", owners: "alice=U01ABCDEF,bob=U02GHIJKL"},
		{name: "Invalid owners fail before anything is posted", owners: "alice", expectError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &flag{
				SlackWebhookEndpoint: "https://example.com/hook",
				Owners:               tt.owners,
				CortexEndpoint:       "https://example.com/cortex",
				CortexUsername:       "user",
				CortexPassword:       "password",
			}

			err := f.Validate()
			if tt.expectError && err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !tt.expectError && err != nil {
				t.Fatalf("expected err to be nil, got %s", err)
			}
		})
	}
}

func Test_Validate_OwnerLookup(t *testing.T) {
	tests := []struct {
		name        string
		domain      string
		token       string
		expectError bool
	}{
		{name: "Lookup disabled"},
		{name: "Token without domain is ignored", token: testToken},
		{name: "Domain and token", domain: testDomain, token: testToken},
		{name: "Domain without token", domain: testDomain, expectError: true},
		{name: "Email address instead of domain", domain: "alice@example.com", token: testToken, expectError: true},
		{name: "No top level domain", domain: "example", token: testToken, expectError: true},
		{name: "Whitespace only token", domain: testDomain, token: " \n", expectError: true},
		{name: "Token with trailing newline", domain: testDomain, token: testToken + "\n"},
		{name: "Upper case domain", domain: "Example.com", token: testToken, expectError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := &flag{
				SlackWebhookEndpoint: "https://example.com/hook",
				OwnerEmailDomain:     tt.domain,
				SlackLookupToken:     tt.token,
				CortexEndpoint:       "https://example.com/cortex",
				CortexUsername:       "user",
				CortexPassword:       "password",
			}

			err := f.Validate()
			if tt.expectError && err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !tt.expectError && err != nil {
				t.Fatalf("expected err to be nil, got %s", err)
			}
		})
	}
}

func Test_Init_DoesNotPrintTheToken(t *testing.T) {
	t.Setenv(env.SlackLookupToken, testToken)

	f := &flag{}
	cmd := &cobra.Command{}
	f.Init(cmd)

	if f.SlackLookupToken != testToken {
		t.Fatalf("expected the token from the environment, got %q", f.SlackLookupToken)
	}
	if usage := cmd.Flags().FlagUsages(); strings.Contains(usage, testToken) {
		t.Fatalf("the usage text prints the token:\n%s", usage)
	}
}
