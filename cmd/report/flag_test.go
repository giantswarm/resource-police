package report

import "testing"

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
