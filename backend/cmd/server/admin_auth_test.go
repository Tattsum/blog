package main

import (
	"net/http"
	"testing"

	"github.com/Tattsum/blog/backend/internal/infrastructure/cfaccess"
)

func TestAdminAuth(t *testing.T) {
	access, err := cfaccess.New("https://team.cloudflareaccess.com", "blog-admin-aud", http.DefaultClient)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name            string
		access          *cfaccess.Verifier
		adminKey        string
		wantLoginAccess bool
		wantAdminKey    string
	}{
		{name: "without Access the admin key keeps working", access: nil, adminKey: "secret", wantAdminKey: "secret"},
		{name: "with Access login needs a verified token", access: access, wantLoginAccess: true},
		{name: "with Access the admin key is ignored", access: access, adminKey: "secret", wantLoginAccess: true, wantAdminKey: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			loginAccess, adminKey := adminAuth(tt.access, tt.adminKey)
			if (loginAccess != nil) != tt.wantLoginAccess {
				t.Fatalf("login access present = %v, want %v", loginAccess != nil, tt.wantLoginAccess)
			}
			if adminKey != tt.wantAdminKey {
				t.Fatalf("admin key = %q, want %q", adminKey, tt.wantAdminKey)
			}
		})
	}
}
