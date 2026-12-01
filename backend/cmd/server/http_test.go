package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"testing"

	uploadapp "github.com/Tattsum/blog/backend/internal/application/upload"
	"github.com/Tattsum/blog/backend/internal/interface/rpc"
	uploadhandler "github.com/Tattsum/blog/backend/internal/interface/upload"
	blogv1connect "github.com/Tattsum/blog/gen/blog/v1/blogv1connect"
)

type videoSink struct{}

func (videoSink) Put(_ context.Context, _ string, _ string, body io.Reader) (string, error) {
	n, err := io.Copy(io.Discard, body)
	if err == nil && n != uploadapp.MaxVideoSize {
		return "", io.ErrUnexpectedEOF
	}
	return "https://media.example.invalid/video.mp4", err
}

func TestAdminHTTPProtocols(t *testing.T) {
	t.Setenv("CORS_ALLOWED_ORIGINS", "https://admin.example.invalid")
	mux := http.NewServeMux()
	mux.Handle("/upload", uploadhandler.NewHandler(videoSink{}, "test-key", nil))
	server := httptest.NewUnstartedServer(nil)
	server.Config = newHTTPServer("", mux)
	server.Start()
	defer server.Close()

	t.Run("HTTP1 preflight allows an explicit AI provider", func(t *testing.T) {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodOptions, server.URL+"/blog.v1.AIService/Proofread", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Origin", "https://admin.example.invalid")
		req.Header.Set("Access-Control-Request-Method", "POST")
		req.Header.Set("Access-Control-Request-Headers", "authorization,content-type,x-ai-provider")
		resp, err := server.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.ProtoMajor != 1 || resp.StatusCode != http.StatusNoContent || !strings.Contains(strings.ToLower(resp.Header.Get("Access-Control-Allow-Headers")), "x-ai-provider") {
			t.Fatalf("preflight: %s %s, allowed headers %q", resp.Proto, resp.Status, resp.Header.Get("Access-Control-Allow-Headers"))
		}
	})
	t.Run("h2c accepts a 100 MiB video", func(t *testing.T) {
		var envelope bytes.Buffer
		form := multipart.NewWriter(&envelope)
		_, err := form.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {`form-data; name="file"; filename="video.mp4"`},
			"Content-Type":        {"video/mp4"},
		})
		if err != nil {
			t.Fatal(err)
		}
		start := envelope.Len()
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		body := io.MultiReader(bytes.NewReader(envelope.Bytes()[:start]), bytes.NewReader(make([]byte, uploadapp.MaxVideoSize)), bytes.NewReader(envelope.Bytes()[start:]))
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+"/upload", body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", form.FormDataContentType())
		req.Header.Set("X-Admin-Key", "test-key")
		protocols := new(http.Protocols)
		protocols.SetUnencryptedHTTP2(true)
		transport := &http.Transport{Protocols: protocols}
		defer transport.CloseIdleConnections()
		resp, err := (&http.Client{Transport: transport}).Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.ProtoMajor != 2 || resp.StatusCode != http.StatusOK {
			t.Fatalf("upload: %s %s", resp.Proto, resp.Status)
		}
	})
}

func TestRPCReadLimitOverH2C(t *testing.T) {
	mux := http.NewServeMux()
	path, handler := blogv1connect.NewAIServiceHandler(rpc.NewAIServer("test-key", nil, "", nil, nil), rpcReadLimit)
	mux.Handle(path, handler)
	server := httptest.NewUnstartedServer(nil)
	server.Config = newHTTPServer("", mux)
	server.Start()
	defer server.Close()

	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	transport := &http.Transport{Protocols: protocols}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}

	const maxAIRunes = 100_000
	tests := []struct {
		name     string
		text     string
		wantCode string
	}{
		{"本文が上限を超える RPC は ResourceExhausted で拒否されハンドラに届かない", strings.Repeat("a", rpcReadMaxBytes+1), "resource_exhausted"},
		{"10 万文字の 4 バイト文字を含む JSON は上限で弾かれずハンドラに届く", strings.Repeat("😀", maxAIRunes), "permission_denied"},
		{"10 万文字の制御文字を \\u00XX にエスケープした JSON は上限で弾かれずハンドラに届く", strings.Repeat(`\u0001`, maxAIRunes), "permission_denied"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body := `{"text":"` + tt.text + `"}`
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+path+"Summarize", strings.NewReader(body))
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Content-Type", "application/json")
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = resp.Body.Close() }()
			var got struct {
				Code string `json:"code"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&got); err != nil {
				t.Fatal(err)
			}
			if resp.ProtoMajor != 2 || got.Code != tt.wantCode {
				t.Fatalf("Summarize: %s %s, code %q, want %q", resp.Proto, resp.Status, got.Code, tt.wantCode)
			}
		})
	}
}
