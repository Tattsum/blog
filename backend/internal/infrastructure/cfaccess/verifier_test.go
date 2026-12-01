package cfaccess_test

import (
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"

	"github.com/Tattsum/blog/backend/internal/infrastructure/cfaccess"
)

const (
	blogAudience      = "blog-admin-aud"
	translateAudience = "translate-aud"
	trustedKeyID      = "trusted"
)

type accessTeam struct {
	server  *httptest.Server
	trusted *rsa.PrivateKey
}

func newAccessTeam(t *testing.T) accessTeam {
	t.Helper()
	trusted, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	keys := jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: &trusted.PublicKey, KeyID: trustedKeyID, Algorithm: string(jose.RS256), Use: "sig"}}}
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/cdn-cgi/access/certs" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(keys)
	}))
	t.Cleanup(server.Close)
	return accessTeam{server: server, trusted: trusted}
}

func (a accessTeam) verifier(t *testing.T) *cfaccess.Verifier {
	t.Helper()
	v, err := cfaccess.New(a.server.URL, blogAudience, a.server.Client())
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func (a accessTeam) userClaims() map[string]any {
	now := time.Now()
	return map[string]any{
		"iss":   a.server.URL,
		"aud":   []string{blogAudience},
		"email": "admin@example.com",
		"sub":   "user-id",
		"iat":   now.Unix(),
		"nbf":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}
}

func sign(t *testing.T, alg jose.SignatureAlgorithm, key any, keyID string, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: alg, Key: key}, (&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", keyID))
	if err != nil {
		t.Fatal(err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signed, err := signer.Sign(payload)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := signed.CompactSerialize()
	if err != nil {
		t.Fatal(err)
	}
	return compact
}

func keysUnavailable(err error) bool {
	unavailable, ok := errors.AsType[interface {
		error
		Unavailable() bool
	}](err)
	return ok && unavailable.Unavailable()
}

func assertionHeader(assertion string) http.Header {
	h := http.Header{}
	if assertion != "" {
		h.Set(cfaccess.AssertionHeader, assertion)
	}
	return h
}

func TestVerifierVerify(t *testing.T) {
	team := newAccessTeam(t)
	untrusted, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	with := func(edit func(claims map[string]any)) map[string]any {
		claims := team.userClaims()
		edit(claims)
		return claims
	}

	tests := []struct {
		name      string
		assertion string
		valid     bool
		wantErr   error
	}{
		{
			name:      "user token for the blog application",
			assertion: sign(t, jose.RS256, team.trusted, trustedKeyID, team.userClaims()),
			valid:     true,
		},
		{
			name:      "audience given as a single string",
			assertion: sign(t, jose.RS256, team.trusted, trustedKeyID, with(func(c map[string]any) { c["aud"] = blogAudience })),
			valid:     true,
		},
		{
			name:      "missing header",
			assertion: "",
			wantErr:   cfaccess.ErrMissingAssertion,
		},
		{
			name:      "token for another application of the same team",
			assertion: sign(t, jose.RS256, team.trusted, trustedKeyID, with(func(c map[string]any) { c["aud"] = []string{translateAudience} })),
		},
		{
			name:      "token from another issuer",
			assertion: sign(t, jose.RS256, team.trusted, trustedKeyID, with(func(c map[string]any) { c["iss"] = "https://other.cloudflareaccess.com" })),
		},
		{
			name:      "expired token",
			assertion: sign(t, jose.RS256, team.trusted, trustedKeyID, with(func(c map[string]any) { c["exp"] = time.Now().Add(-time.Minute).Unix() })),
		},
		{
			name:      "token not valid yet",
			assertion: sign(t, jose.RS256, team.trusted, trustedKeyID, with(func(c map[string]any) { c["nbf"] = time.Now().Add(time.Hour).Unix() })),
		},
		{
			name:      "token signed by an unknown key",
			assertion: sign(t, jose.RS256, untrusted, "unknown", team.userClaims()),
		},
		{
			name:      "token signed by an unknown key with a trusted key id",
			assertion: sign(t, jose.RS256, untrusted, trustedKeyID, team.userClaims()),
		},
		{
			name:      "HMAC-signed token",
			assertion: sign(t, jose.HS256, []byte("shared-secret-of-at-least-32-bytes!"), trustedKeyID, team.userClaims()),
		},
		{
			name: "service token without a user email",
			assertion: sign(t, jose.RS256, team.trusted, trustedKeyID, with(func(c map[string]any) {
				delete(c, "email")
				c["sub"] = ""
				c["common_name"] = "service-token-client-id.access"
			})),
			wantErr: cfaccess.ErrNoUserEmail,
		},
		{
			name:      "malformed token",
			assertion: "not-a-jwt",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := team.verifier(t).Verify(t.Context(), assertionHeader(tt.assertion))
			switch {
			case tt.valid:
				if err != nil {
					t.Fatalf("Verify() = %v, want nil", err)
				}
			case err == nil:
				t.Fatal("Verify() = nil, want an error")
			case tt.wantErr != nil && !errors.Is(err, tt.wantErr):
				t.Fatalf("Verify() = %v, want %v", err, tt.wantErr)
			case keysUnavailable(err):
				t.Fatalf("Verify() = %v, a rejected token must not be reported as unavailable keys", err)
			}
		})
	}
}

func TestVerifierVerifyReportsUnavailableKeys(t *testing.T) {
	team := newAccessTeam(t)
	tests := []struct {
		name    string
		handler http.HandlerFunc
		closed  bool
	}{
		{
			name: "certs endpoint answers with an error status",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				http.Error(w, "unavailable", http.StatusServiceUnavailable)
			},
		},
		{
			name:    "certs endpoint is unreachable",
			handler: func(http.ResponseWriter, *http.Request) {},
			closed:  true,
		},
		{
			name: "certs endpoint does not answer in time",
			handler: func(_ http.ResponseWriter, r *http.Request) {
				<-r.Context().Done()
			},
		},
		{
			name: "certs endpoint disconnects before the full key set arrives",
			handler: func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set("Content-Length", "1024")
				_, _ = w.Write([]byte("{"))
			},
		},
		{
			name: "certs endpoint sends headers but the key set times out",
			handler: func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusOK)
				if err := http.NewResponseController(w).Flush(); err != nil {
					t.Errorf("flush certs headers: %v", err)
					return
				}
				<-r.Context().Done()
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			certs := httptest.NewTLSServer(tt.handler)
			t.Cleanup(certs.Close)
			client := certs.Client()
			client.Timeout = 200 * time.Millisecond
			v, err := cfaccess.New(certs.URL, blogAudience, client)
			if err != nil {
				t.Fatal(err)
			}
			if tt.closed {
				certs.Close()
			}
			claims := team.userClaims()
			claims["iss"] = certs.URL

			err = v.Verify(t.Context(), assertionHeader(sign(t, jose.RS256, team.trusted, trustedKeyID, claims)))

			if !keysUnavailable(err) {
				t.Fatalf("Verify() = %v, want an unavailable-keys error", err)
			}
		})
	}
}

func TestNew(t *testing.T) {
	tests := []struct {
		name       string
		teamDomain string
		audience   string
		wantErr    bool
	}{
		{name: "team domain URL", teamDomain: "https://team.cloudflareaccess.com", audience: blogAudience},
		{name: "team domain URL with trailing slash", teamDomain: "https://team.cloudflareaccess.com/", audience: blogAudience},
		{name: "plain HTTP", teamDomain: "http://team.cloudflareaccess.com", audience: blogAudience, wantErr: true},
		{name: "host without scheme", teamDomain: "team.cloudflareaccess.com", audience: blogAudience, wantErr: true},
		{name: "certs URL instead of team domain", teamDomain: "https://team.cloudflareaccess.com/cdn-cgi/access/certs", audience: blogAudience, wantErr: true},
		{name: "missing audience", teamDomain: "https://team.cloudflareaccess.com", audience: " ", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := cfaccess.New(tt.teamDomain, tt.audience, http.DefaultClient)
			if (err != nil) != tt.wantErr {
				t.Fatalf("New() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestNewFromEnv(t *testing.T) {
	tests := []struct {
		name         string
		teamDomain   string
		audience     string
		wantVerifier bool
		wantErr      error
	}{
		{name: "both unset disables verification"},
		{name: "both set enables verification", teamDomain: "https://team.cloudflareaccess.com", audience: blogAudience, wantVerifier: true},
		{name: "only team domain", teamDomain: "https://team.cloudflareaccess.com", wantErr: cfaccess.ErrIncompleteConfig},
		{name: "only audience", audience: blogAudience, wantErr: cfaccess.ErrIncompleteConfig},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("ACCESS_TEAM_DOMAIN", tt.teamDomain)
			t.Setenv("ACCESS_AUD", tt.audience)
			v, err := cfaccess.NewFromEnv()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("NewFromEnv() error = %v, want %v", err, tt.wantErr)
			}
			if (v != nil) != tt.wantVerifier {
				t.Fatalf("NewFromEnv() verifier = %v, want present %v", v, tt.wantVerifier)
			}
		})
	}
}
