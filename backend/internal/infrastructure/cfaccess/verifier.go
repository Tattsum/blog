package cfaccess

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
)

const (
	AssertionHeader = "Cf-Access-Jwt-Assertion"
	certsPath       = "/cdn-cgi/access/certs"
	certsTimeout    = 5 * time.Second
)

var (
	ErrIncompleteConfig = errors.New("cfaccess: ACCESS_TEAM_DOMAIN and ACCESS_AUD must be set together")
	ErrMissingAssertion = errors.New("cfaccess: missing Cf-Access-Jwt-Assertion header")
	ErrNoUserEmail      = errors.New("cfaccess: token has no user email")
)

type keysUnavailableError struct {
	err error
}

func (e keysUnavailableError) Error() string {
	return "cfaccess: signing keys are unavailable: " + e.err.Error()
}

func (e keysUnavailableError) Unwrap() error { return e.err }

func (keysUnavailableError) Unavailable() bool { return true }

type certsTransport struct {
	base http.RoundTripper
}

func (t certsTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := t.base.RoundTrip(req)
	if err != nil {
		return nil, keysUnavailableError{err: err}
	}
	if resp.StatusCode != http.StatusOK {
		_ = resp.Body.Close()
		return nil, keysUnavailableError{err: fmt.Errorf("certs endpoint returned %s", resp.Status)}
	}
	// go-oidc は本文の読み取りエラーを %v で包むため、渡した後では通信障害を識別できない。
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		return nil, keysUnavailableError{err: err}
	}
	resp.Body = io.NopCloser(bytes.NewReader(body))
	return resp, nil
}

type Verifier struct {
	keys     *oidc.RemoteKeySet
	idTokens *oidc.IDTokenVerifier
}

func New(teamDomain, audience string, client *http.Client) (*Verifier, error) {
	issuer, err := issuerFromTeamDomain(teamDomain)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(audience) == "" {
		return nil, errors.New("cfaccess: audience is required")
	}
	certsClient := &http.Client{Transport: certsTransport{base: http.DefaultTransport}}
	if client != nil {
		certsClient.Timeout = client.Timeout
		if client.Transport != nil {
			certsClient.Transport = certsTransport{base: client.Transport}
		}
	}
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(context.Background(), certsClient), issuer+certsPath)
	return &Verifier{
		keys: keys,
		idTokens: oidc.NewVerifier(issuer, keys, &oidc.Config{
			ClientID:             strings.TrimSpace(audience),
			SupportedSigningAlgs: []string{oidc.RS256},
		}),
	}, nil
}

func NewFromEnv() (*Verifier, error) {
	teamDomain := strings.TrimSpace(os.Getenv("ACCESS_TEAM_DOMAIN"))
	audience := strings.TrimSpace(os.Getenv("ACCESS_AUD"))
	if teamDomain == "" && audience == "" {
		return nil, nil
	}
	if teamDomain == "" || audience == "" {
		return nil, ErrIncompleteConfig
	}
	return New(teamDomain, audience, &http.Client{Timeout: certsTimeout})
}

func (v *Verifier) Verify(ctx context.Context, header http.Header) error {
	assertion := header.Get(AssertionHeader)
	if assertion == "" {
		return ErrMissingAssertion
	}
	// IDTokenVerifier は鍵の取得失敗を %v で包み直して連鎖を切るので、鍵の取得失敗を見分けるために先に署名だけを確かめる。
	if _, err := v.keys.VerifySignature(ctx, assertion); err != nil {
		return signatureError(err)
	}
	token, err := v.idTokens.Verify(ctx, assertion)
	if err != nil {
		return fmt.Errorf("cfaccess: verify assertion: %w", err)
	}
	var claims struct {
		Email string `json:"email"`
	}
	if err := token.Claims(&claims); err != nil {
		return fmt.Errorf("cfaccess: decode claims: %w", err)
	}
	// サービストークンの JWT は email を持たない。許すとポリシーに Service Auth が足されたときに人以外もログインできる。
	if claims.Email == "" {
		return ErrNoUserEmail
	}
	return nil
}

func signatureError(err error) error {
	_, wrapped := errors.AsType[keysUnavailableError](err)
	urlErr, isURLErr := errors.AsType[*url.Error](err)
	// http.Client はタイムアウト時にエラーを作り直すので、Transport で包んだ keysUnavailableError が連鎖に残らない。
	if !wrapped && isURLErr && urlErr.Timeout() {
		err = keysUnavailableError{err: err}
	}
	return fmt.Errorf("cfaccess: verify signature: %w", err)
}

func issuerFromTeamDomain(teamDomain string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(teamDomain))
	if err != nil {
		return "", fmt.Errorf("cfaccess: parse team domain: %w", err)
	}
	if u.Scheme != "https" || u.Host == "" || strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.User != nil {
		return "", fmt.Errorf("cfaccess: team domain must look like https://<team>.cloudflareaccess.com, got %q", teamDomain)
	}
	return "https://" + u.Host, nil
}
