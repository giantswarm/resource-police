package slack

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	testSlackToken  = "test-token"
	testAliceID     = "U01ABCDEF"
	testHTML        = "<html>"
	testNotJSON     = "Not JSON"
	testRateLimited = "Rate limited with header"
)

func Test_LookupByEmail(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		body        string
		expectedID  string
		known       bool
		expectError bool
	}{
		{name: "User found", status: http.StatusOK, body: `{"ok":true,"user":{"id":"U01ABCDEF","deleted":false}}`, expectedID: testAliceID, known: true},
		{name: "User not found", status: http.StatusOK, body: `{"ok":false,"error":"users_not_found"}`},
		{name: "Guest is known but has no ID", status: http.StatusOK, body: `{"ok":true,"user":{"id":"U01ABCDEF","is_restricted":true}}`, known: true},
		{name: "Single-channel guest is known but has no ID", status: http.StatusOK, body: `{"ok":true,"user":{"id":"U01ABCDEF","is_ultra_restricted":true}}`, known: true},
		{name: "User deactivated is known but has no ID", status: http.StatusOK, body: `{"ok":true,"user":{"id":"U01ABCDEF","deleted":true}}`, known: true},
		{name: "Missing scope", status: http.StatusOK, body: `{"ok":false,"error":"missing_scope"}`, expectError: true},
		{name: "Invalid token", status: http.StatusOK, body: `{"ok":false,"error":"invalid_auth"}`, expectError: true},
		{name: "Rate limited", status: http.StatusTooManyRequests, body: ``, expectError: true},
		{name: "Server error", status: http.StatusBadGateway, body: ``, expectError: true},
		{name: testNotJSON, status: http.StatusOK, body: testHTML, expectError: true},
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
				if r.URL.Path != "/users.lookupByEmail" {
					t.Errorf("unexpected path %s", r.URL.Path)
				}
				if r.URL.RawQuery != "" {
					t.Errorf("the email must not be sent in the URL, got %q", r.URL.RawQuery)
				}
				if err := r.ParseForm(); err != nil {
					t.Errorf("could not parse the form: %s", err)
					return
				}
				if got := r.PostForm.Get("email"); got != "alice@example.com" {
					t.Errorf("unexpected email %q", got)
				}
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			l, err := NewLookup(LookupConfig{Token: testSlackToken, BaseURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}

			id, known, err := l.LookupByEmail("alice@example.com")
			if tt.expectError && err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !tt.expectError && err != nil {
				t.Fatalf("expected err to be nil, got %s", err)
			}
			if id != tt.expectedID {
				t.Fatalf("expected ID %q, got %q", tt.expectedID, id)
			}
			if known != tt.known {
				t.Fatalf("expected known to be %t, got %t", tt.known, known)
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
		testNotJSON:     testHTML,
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

			l, err := NewLookup(LookupConfig{Token: testSlackToken, BaseURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}

			_, _, err = l.LookupByEmail("alice@example.com")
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

	l, err := NewLookup(LookupConfig{Token: testSlackToken, BaseURL: endpoint})
	if err != nil {
		t.Fatal(err)
	}

	_, _, err = l.LookupByEmail("alice@example.com")
	if err == nil {
		t.Fatal("expected an error, got nil")
	}
	if strings.Contains(err.Error(), testSlackToken) || strings.Contains(err.Error(), "alice@example.com") {
		t.Fatalf("the error leaks the token or the email address: %s", err)
	}
}

const (
	testDomain  = "example.com"
	testPageOne = `{"ok":true,"members":[
		{"id":"U01ABCDEF","name":"alice","real_name":"Alice A","profile":{"display_name":"Alice","email":"alice.a@example.com"}},
		{"id":"U02GHIJKL","name":"bob.b","profile":{"display_name":"","real_name":"Bob","email":"bobby@example.com"}},
		{"id":"U03MNOPQR","name":"dave","profile":{"display_name":"Dave","email":"dave@example.com"},"deleted":true},
		{"id":"B04STUVWX","name":"carolbot","is_bot":true,"profile":{"display_name":"Carol","email":"carol@example.com"}},
		{"id":"U05YZABCD","name":"erin","profile":{"display_name":"Robin","email":"robin@external.org"}},
		{"id":"U09HIJKLM","name":"gina","is_restricted":true,"profile":{"display_name":"Gina","email":"gina@example.com"}},
		{"id":"U14ABCDEF","name":"gus","is_ultra_restricted":true,"profile":{"display_name":"Gus","email":"gus@example.com"}},
		{"id":"U10NOPQRS","name":"dm","profile":{"display_name":"Dana","email":"d.m@example.com"}},
		{"id":"U11TUVWXY","name":"ed","real_name":"Eddie","profile":{"display_name":"","real_name":"","email":"ed@example.com"}}
	],"response_metadata":{"next_cursor":"page2"}}`
	testPageTwo = `{"ok":true,"members":[
		{"id":"U01ABCDEF","name":"alice","real_name":"Alice A","profile":{"display_name":"Alice","email":"alice.a@example.com"}},
		{"id":"U06EFGHIJ","name":"robin","profile":{"display_name":"Robin","email":"robin.k@example.com"}},
		{"id":"U07KLMNOP","name":"max.one","profile":{"display_name":"Max","email":"max1@example.com"}},
		{"id":"U08QRSTUV","name":"max.two","profile":{"display_name":"max","email":"max2@example.com"}}
	],"response_metadata":{"next_cursor":""}}`
)

// newListServer serves the two pages above and counts the requests.
func newListServer(t *testing.T, requests *int) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/users.list" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		*requests++
		if err := r.ParseForm(); err != nil {
			t.Errorf("could not parse the form: %s", err)
			return
		}
		if r.PostForm.Get("cursor") == "page2" {
			_, _ = w.Write([]byte(testPageTwo))
			return
		}
		_, _ = w.Write([]byte(testPageOne))
	}))
}

func Test_FindByHandle(t *testing.T) {
	tests := []struct {
		name       string
		handle     string
		expectedID string
	}{
		{name: "Username", handle: "alice", expectedID: testAliceID},
		{name: "Username, ignoring case", handle: "ALICE", expectedID: testAliceID},
		{name: "Display name that differs from the username", handle: "dana", expectedID: "U10NOPQRS"},
		{name: "Username with a dot", handle: "bob.b", expectedID: "U02GHIJKL"},
		{name: "Real name of the profile", handle: "bob", expectedID: "U02GHIJKL"},
		{name: "Real name of the member", handle: "eddie", expectedID: "U11TUVWXY"},
		{name: "Member listed on two pages is not ambiguous", handle: "Alice", expectedID: testAliceID},
		{name: "Empty handle", handle: ""},
		{name: "Guest", handle: "gina"},
		{name: "Single-channel guest", handle: "gus"},
		{name: "Match on the second page", handle: "robin", expectedID: "U06EFGHIJ"},
		{name: "Deactivated member", handle: "dave"},
		{name: "Bot", handle: "carolbot"},
		{name: "Member with an email address in another domain is ignored", handle: "erin"},
		{name: "Part of a name is not enough", handle: "ali"},
		{name: "Two members match", handle: "max"},
		{name: "Nobody matches", handle: "zed"},
	}

	requests := 0
	server := newListServer(t, &requests)
	defer server.Close()

	l, err := NewLookup(LookupConfig{Token: testSlackToken, BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := l.FindByHandle(tt.handle, testDomain)
			if err != nil {
				t.Fatalf("expected err to be nil, got %s", err)
			}
			if id != tt.expectedID {
				t.Fatalf("expected ID %q, got %q", tt.expectedID, id)
			}
		})
	}

	// Both pages are read once, however many handles are looked up.
	if requests != 2 {
		t.Fatalf("expected 2 requests to users.list, got %d", requests)
	}
}

func Test_FindByHandle_Errors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		body   string
	}{
		{name: "Missing scope", status: http.StatusOK, body: `{"ok":false,"error":"missing_scope"}`},
		{name: "Rate limited", status: http.StatusTooManyRequests},
		{name: testNotJSON, status: http.StatusOK, body: testHTML},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()

			l, err := NewLookup(LookupConfig{Token: testSlackToken, BaseURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}

			id, err := l.FindByHandle("alice", testDomain)
			if err == nil {
				t.Fatal("expected an error, got nil")
			}
			if id != "" {
				t.Fatalf("expected no ID, got %q", id)
			}
			if strings.Contains(err.Error(), testSlackToken) {
				t.Fatalf("the error leaks the token: %s", err)
			}
		})
	}
}

func Test_FindByHandle_EndlessPages(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		_, _ = w.Write([]byte(`{"ok":true,"members":[],"response_metadata":{"next_cursor":"again"}}`))
	}))
	defer server.Close()

	l, err := NewLookup(LookupConfig{Token: testSlackToken, BaseURL: server.URL})
	if err != nil {
		t.Fatal(err)
	}

	if _, err = l.FindByHandle("alice", testDomain); err == nil {
		t.Fatal("expected an error, got nil")
	}
	if requests != maxMembersPages {
		t.Fatalf("expected %d requests to users.list, got %d", maxMembersPages, requests)
	}
}

// rateLimitedServer answers the first limited requests with a 429 and the
// Retry-After header, then with an unknown user.
func rateLimitedServer(t *testing.T, retryAfter string, limited int, requests *int) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*requests++
		if *requests <= limited {
			if retryAfter != "" {
				w.Header().Set("Retry-After", retryAfter)
			}
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`{"ok":true,"user":{"id":"U01ABCDEF"}}`))
	}))
}

func Test_LookupByEmail_RetriesOnceAfterShortRateLimit(t *testing.T) {
	tests := []struct {
		name             string
		retryAfter       string
		limited          int
		expectedRequests int
		expectedWaits    []time.Duration
		expectError      bool
	}{
		{name: "Short wait is repeated", retryAfter: "2", limited: 1, expectedRequests: 2, expectedWaits: []time.Duration{2 * time.Second}},
		{name: "Rate limited twice is an error", retryAfter: "2", limited: 2, expectedRequests: 2, expectedWaits: []time.Duration{2 * time.Second}, expectError: true},
		{name: "Long wait is not waited for", retryAfter: "30", limited: 1, expectedRequests: 1, expectError: true},
		{name: "No Retry-After header", limited: 1, expectedRequests: 1, expectError: true},
		{name: "Retry-After is not a number", retryAfter: "soon", limited: 1, expectedRequests: 1, expectError: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			requests := 0
			server := rateLimitedServer(t, tt.retryAfter, tt.limited, &requests)
			defer server.Close()

			l, err := NewLookup(LookupConfig{Token: testSlackToken, BaseURL: server.URL})
			if err != nil {
				t.Fatal(err)
			}
			var waits []time.Duration
			l.sleep = func(d time.Duration) { waits = append(waits, d) }

			id, _, err := l.LookupByEmail("alice@example.com")
			if tt.expectError && err == nil {
				t.Fatal("expected an error, got nil")
			}
			if !tt.expectError && (err != nil || id != testAliceID) {
				t.Fatalf("expected the ID %s, got %q and %v", testAliceID, id, err)
			}
			if requests != tt.expectedRequests {
				t.Fatalf("expected %d requests, got %d", tt.expectedRequests, requests)
			}
			if len(waits) != len(tt.expectedWaits) || (len(waits) == 1 && waits[0] != tt.expectedWaits[0]) {
				t.Fatalf("expected the waits %v, got %v", tt.expectedWaits, waits)
			}
		})
	}
}
