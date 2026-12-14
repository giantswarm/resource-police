package slack

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	testSlackToken  = "test-token"
	testRateLimited = "Rate limited with header"
)

func Test_LookupByEmail(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		body        string
		expectedID  string
		expectError bool
	}{
		{name: "User found", status: http.StatusOK, body: `{"ok":true,"user":{"id":"U01ABCDEF","deleted":false}}`, expectedID: "U01ABCDEF"},
		{name: "User not found", status: http.StatusOK, body: `{"ok":false,"error":"users_not_found"}`},
		{name: "User deactivated", status: http.StatusOK, body: `{"ok":true,"user":{"id":"U01ABCDEF","deleted":true}}`},
		{name: "Missing scope", status: http.StatusOK, body: `{"ok":false,"error":"missing_scope"}`, expectError: true},
		{name: "Invalid token", status: http.StatusOK, body: `{"ok":false,"error":"invalid_auth"}`, expectError: true},
		{name: "Rate limited", status: http.StatusTooManyRequests, body: ``, expectError: true},
		{name: "Server error", status: http.StatusBadGateway, body: ``, expectError: true},
		{name: "Not JSON", status: http.StatusOK, body: `<html>`, expectError: true},
		{name: "Unexpected user ID", status: http.StatusOK, body: `{"ok":true,"user":{"id":"x"}}`, expectError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodPost {
					t.Errorf("expected a POST, got %s", r.Method)
				}
				if got := r.Header.Get("Authorization"); got != "Bearer "+testSlackToken {
					t.Errorf("unexpected Authorization header %q", got)
				}
				if r.URL.RawQuery != "" {
					t.Errorf("the email must not be sent in the URL, got %q", r.URL.RawQuery)
				}
				if err := r.ParseForm(); err != nil {
					t.Fatal(err)
				}
				if got := r.PostForm.Get("email"); got != "alice@example.com" {
					t.Errorf("unexpected email %q", got)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			l, err := NewLookup(LookupConfig{Token: testSlackToken, Endpoint: server.URL})
			if err != nil {
				t.Fatal(err)
			}

			id, err := l.LookupByEmail("alice@example.com")
			if tt.expectError && err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !tt.expectError && err != nil {
				t.Fatalf("expected err to be nil, got %s", err)
			}
			if id != tt.expectedID {
				t.Fatalf("expected ID %q, got %q", tt.expectedID, id)
			}
		})
	}
}

func Test_NewLookup_RequiresToken(t *testing.T) {
	if _, err := NewLookup(LookupConfig{}); err == nil {
		t.Fatal("expected an error, got nil")
	}
}

func Test_LookupByEmail_ErrorsDoNotLeakSecrets(t *testing.T) {
	bodies := map[string]string{
		testRateLimited: "",
		"Slack error":   `{"ok":false,"error":"invalid_auth"}`,
		"Not JSON":      `<html>`,
	}

	for name, body := range bodies {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if name == testRateLimited {
					w.Header().Set("Retry-After", "30")
					w.WriteHeader(http.StatusTooManyRequests)
					return
				}
				_, _ = w.Write([]byte(body))
			}))
			defer server.Close()

			l, err := NewLookup(LookupConfig{Token: testSlackToken, Endpoint: server.URL})
			if err != nil {
				t.Fatal(err)
			}

			_, err = l.LookupByEmail("alice@example.com")
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			if strings.Contains(err.Error(), testSlackToken) || strings.Contains(err.Error(), "alice@example.com") {
				t.Fatalf("the error leaks the token or the email address: %s", err)
			}
			if name == testRateLimited && !strings.Contains(err.Error(), "retry after 30 seconds") {
				t.Fatalf("expected the Retry-After value in the error, got: %s", err)
			}
		})
	}
}

func Test_LookupByEmail_TransportError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	endpoint := server.URL
	server.Close()

	l, err := NewLookup(LookupConfig{Token: testSlackToken, Endpoint: endpoint})
	if err != nil {
		t.Fatal(err)
	}

	_, err = l.LookupByEmail("alice@example.com")
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if strings.Contains(err.Error(), testSlackToken) || strings.Contains(err.Error(), "alice@example.com") {
		t.Fatalf("the error leaks the token or the email address: %s", err)
	}
}
