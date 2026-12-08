package pwnedpasswords_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Tattsum/blog/backend/internal/infrastructure/pwnedpasswords"
)

// SHA-1("password") = 5BAA61E4C9B93F3F0682250B6CF8331B7EE68FD8
const (
	rangePrefix = "5BAA6"
	rangeSuffix = "1E4C9B93F3F0682250B6CF8331B7EE68FD8"
)

func TestCheckerIsPwned(t *testing.T) {
	tests := []struct {
		name        string
		status      int
		body        string
		delay       time.Duration
		want        bool
		wantErrType bool
	}{
		{name: "found in the range response", status: 200, body: "0018A45C4D1DEF81644B54AB7F969B88D65:3\r\n" + rangeSuffix + ":9545824\r\n", want: true},
		{name: "not in the range response", status: 200, body: "0018A45C4D1DEF81644B54AB7F969B88D65:3\r\n"},
		{name: "padding line with count 0 is ignored", status: 200, body: rangeSuffix + ":0\r\n"},
		{name: "zero-padded zero count is ignored", status: 200, body: rangeSuffix + ":00"},
		{name: "lowercase suffix still matches", status: 200, body: strings.ToLower(rangeSuffix) + ":2\r\n", want: true},
		{name: "empty response is unavailable", status: 200, wantErrType: true},
		{name: "HTML response is unavailable", status: 200, body: "<html>upstream error</html>", wantErrType: true},
		{name: "short suffix is unavailable", status: 200, body: rangeSuffix[1:] + ":1", wantErrType: true},
		{name: "nonhex suffix is unavailable", status: 200, body: "Z" + rangeSuffix[1:] + ":1", wantErrType: true},
		{name: "missing count is unavailable", status: 200, body: rangeSuffix + ":", wantErrType: true},
		{name: "negative count is unavailable", status: 200, body: rangeSuffix + ":-2", wantErrType: true},
		{name: "malformed row after a match is unavailable", status: 200, body: rangeSuffix + ":1\n" + rangeSuffix + ":bad", wantErrType: true},
		{name: "non-200 is unavailable", status: 503, body: "busy", wantErrType: true},
		{name: "timeout is unavailable", status: 200, body: "", delay: 300 * time.Millisecond, wantErrType: true},
		{name: "oversized response is unavailable", status: 200, body: strings.Repeat("A", 5<<20), wantErrType: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				time.Sleep(tt.delay)
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			}))
			t.Cleanup(srv.Close)
			checker := pwnedpasswords.New(srv.URL, &http.Client{Timeout: 100 * time.Millisecond})

			got, err := checker.IsPwned(t.Context(), "password")

			if tt.wantErrType {
				u, ok := err.(interface{ Unavailable() bool })
				if !ok || !u.Unavailable() {
					t.Fatalf("IsPwned() error = %v, want an Unavailable error", err)
				}
				for _, private := range []string{rangePrefix, rangeSuffix, "<html>", ":bad"} {
					if strings.Contains(err.Error(), private) {
						t.Fatalf("error contains range data: %q", err)
					}
				}
				return
			}
			if err != nil || got != tt.want {
				t.Fatalf("IsPwned() = %v, %v; want %v", got, err, tt.want)
			}
		})
	}
}

func TestCheckerSendsOnlyThePrefixWithPadding(t *testing.T) {
	var gotPath, gotPadding, gotAgent, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		gotPadding, gotAgent = r.Header.Get("Add-Padding"), r.Header.Get("User-Agent")
		_, _ = w.Write([]byte(rangeSuffix + ":0\r\n"))
	}))
	t.Cleanup(srv.Close)

	if _, err := pwnedpasswords.New(srv.URL, srv.Client()).IsPwned(t.Context(), "password"); err != nil {
		t.Fatal(err)
	}

	if gotPath != "/range/"+rangePrefix || gotQuery != "" {
		t.Fatalf("request = %q?%q, want only /range/%s", gotPath, gotQuery, rangePrefix)
	}
	if gotPadding != "true" || gotAgent != "blog-backend" {
		t.Fatalf("headers Add-Padding=%q User-Agent=%q", gotPadding, gotAgent)
	}
}

func TestCheckerUnavailableErrorOmitsRequestURL(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	closedURL := closed.URL
	closed.Close()
	slow := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		time.Sleep(300 * time.Millisecond)
	}))
	t.Cleanup(slow.Close)

	tests := []struct {
		name    string
		baseURL string
	}{
		{name: "timeout", baseURL: slow.URL},
		{name: "connection refused", baseURL: closedURL},
		{name: "invalid base URL fails request construction", baseURL: "http://bad host"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			checker := pwnedpasswords.New(tt.baseURL, &http.Client{Timeout: 100 * time.Millisecond})

			_, err := checker.IsPwned(t.Context(), "password")

			if err == nil {
				t.Fatal("IsPwned() error = nil, want an error")
			}
			for _, leaked := range []string{rangePrefix, "range/"} {
				if strings.Contains(err.Error(), leaked) {
					t.Fatalf("error %q contains %q", err, leaked)
				}
			}
		})
	}
}
