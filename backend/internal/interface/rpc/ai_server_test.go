package rpc_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"connectrpc.com/connect"
	blogv1 "github.com/Tattsum/blog/gen/blog/v1"

	"github.com/Tattsum/blog/backend/internal/application/ai"
	rpcpkg "github.com/Tattsum/blog/backend/internal/interface/rpc"
)

func TestAIServer_Proofread(t *testing.T) {
	okGen := &fakeTextGenerator{out: "  特に問題は見つかりませんでした  "}

	tests := []struct {
		name     string
		adminKey string
		header   func(h http.Header)
		text     string
		gen      ai.TextGenerator
		wantCode connect.Code
	}{
		{
			name:     "no_credentials",
			adminKey: "secret",
			header:   func(http.Header) {},
			text:     "本文",
			gen:      okGen,
			wantCode: connect.CodePermissionDenied,
		},
		{
			name:     "wrong_admin_key",
			adminKey: "secret",
			header:   func(h http.Header) { h.Set("X-Admin-Key", "wrong") },
			text:     "本文",
			gen:      okGen,
			wantCode: connect.CodePermissionDenied,
		},
		{
			name:     "empty_text",
			adminKey: "k",
			header:   func(h http.Header) { h.Set("X-Admin-Key", "k") },
			text:     "  ",
			gen:      okGen,
			wantCode: connect.CodeInvalidArgument,
		},
		{
			name:     "ai_not_configured",
			adminKey: "k",
			header:   func(h http.Header) { h.Set("X-Admin-Key", "k") },
			text:     "本文",
			gen:      nil,
			wantCode: connect.CodeFailedPrecondition,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := rpcpkg.NewAIServer(tt.adminKey, nil, "gemini", tt.gen, nil)
			req := connect.NewRequest(&blogv1.ProofreadRequest{Text: tt.text})
			tt.header(req.Header())
			_, err := srv.Proofread(context.Background(), req)
			if err == nil {
				t.Fatal("expected error")
			}
			if connect.CodeOf(err) != tt.wantCode {
				t.Fatalf("code = %v, want %v", connect.CodeOf(err), tt.wantCode)
			}
		})
	}
}

func TestAIServer_Proofread_success(t *testing.T) {
	want := "特に問題は見つかりませんでした"
	srv := rpcpkg.NewAIServer("k", nil, "gemini", &fakeTextGenerator{out: "  " + want + "  "}, nil)
	req := connect.NewRequest(&blogv1.ProofreadRequest{Text: "テスト本文"})
	req.Header().Set("X-Admin-Key", "k")
	res, err := srv.Proofread(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Msg.GetReport() != want {
		t.Fatalf("report = %q, want %q", res.Msg.GetReport(), want)
	}
}

type countingTextGenerator struct {
	calls int
}

func (g *countingTextGenerator) GenerateText(context.Context, string) (string, error) {
	g.calls++
	return "生成結果", nil
}

func adminKeyHeader(h http.Header) { h.Set("X-Admin-Key", "k") }

func TestAIServer_Proofread_inputLimitCountsRunes(t *testing.T) {
	tests := []struct {
		name          string
		text          string
		wantCode      connect.Code
		wantGenCalled bool
	}{
		{
			name:          "exactly_100000_multibyte_runes_is_accepted",
			text:          strings.Repeat("あ", 100_000),
			wantGenCalled: true,
		},
		{
			name:     "100001_multibyte_runes_is_rejected",
			text:     strings.Repeat("あ", 100_001),
			wantCode: connect.CodeInvalidArgument,
		},
		{
			name:          "surrounding_whitespace_is_not_counted",
			text:          "  \n" + strings.Repeat("あ", 100_000) + "\t  ",
			wantGenCalled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gen := &countingTextGenerator{}
			srv := rpcpkg.NewAIServer("k", nil, "gemini", gen, nil)
			req := connect.NewRequest(&blogv1.ProofreadRequest{Text: tt.text})
			adminKeyHeader(req.Header())

			_, err := srv.Proofread(context.Background(), req)

			if tt.wantCode == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if connect.CodeOf(err) != tt.wantCode {
				t.Fatalf("code = %v, want %v (err = %v)", connect.CodeOf(err), tt.wantCode, err)
			}
			if got := gen.calls > 0; got != tt.wantGenCalled {
				t.Fatalf("generator called = %v, want %v", got, tt.wantGenCalled)
			}
		})
	}
}

func TestAIServer_Summarize_inputLimitCountsRunes(t *testing.T) {
	tests := []struct {
		name          string
		text          string
		wantCode      connect.Code
		wantGenCalled bool
	}{
		{
			name:          "exactly_100000_multibyte_runes_is_accepted",
			text:          strings.Repeat("あ", 100_000),
			wantGenCalled: true,
		},
		{
			name:     "100001_multibyte_runes_is_rejected",
			text:     strings.Repeat("あ", 100_001),
			wantCode: connect.CodeInvalidArgument,
		},
		{
			name:          "surrounding_whitespace_is_not_counted",
			text:          "  \n" + strings.Repeat("あ", 100_000) + "\t  ",
			wantGenCalled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gen := &countingTextGenerator{}
			srv := rpcpkg.NewAIServer("k", nil, "gemini", gen, nil)
			req := connect.NewRequest(&blogv1.SummarizeRequest{Text: tt.text})
			adminKeyHeader(req.Header())

			_, err := srv.Summarize(context.Background(), req)

			if tt.wantCode == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if connect.CodeOf(err) != tt.wantCode {
				t.Fatalf("code = %v, want %v (err = %v)", connect.CodeOf(err), tt.wantCode, err)
			}
			if got := gen.calls > 0; got != tt.wantGenCalled {
				t.Fatalf("generator called = %v, want %v", got, tt.wantGenCalled)
			}
		})
	}
}

func TestAIServer_DraftSupport_inputLimitSumsPromptAndBodyRunes(t *testing.T) {
	tests := []struct {
		name          string
		prompt        string
		body          string
		wantCode      connect.Code
		wantGenCalled bool
	}{
		{
			name:          "total_exactly_100000_split_between_prompt_and_body_is_accepted",
			prompt:        strings.Repeat("い", 40_000),
			body:          strings.Repeat("あ", 60_000),
			wantGenCalled: true,
		},
		{
			name:     "total_100001_split_between_prompt_and_body_is_rejected",
			prompt:   strings.Repeat("い", 40_000),
			body:     strings.Repeat("あ", 60_001),
			wantCode: connect.CodeInvalidArgument,
		},
		{
			name:          "prompt_only_exactly_100000_is_accepted",
			prompt:        strings.Repeat("い", 100_000),
			wantGenCalled: true,
		},
		{
			name:     "prompt_only_100001_is_rejected",
			prompt:   strings.Repeat("い", 100_001),
			wantCode: connect.CodeInvalidArgument,
		},
		{
			name:          "body_only_exactly_100000_is_accepted",
			body:          strings.Repeat("あ", 100_000),
			wantGenCalled: true,
		},
		{
			name:     "body_only_100001_is_rejected",
			body:     strings.Repeat("あ", 100_001),
			wantCode: connect.CodeInvalidArgument,
		},
		{
			name:          "prompt_surrounding_whitespace_is_not_counted",
			prompt:        "  " + strings.Repeat("い", 50_000) + "  ",
			body:          strings.Repeat("あ", 50_000),
			wantGenCalled: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			gen := &countingTextGenerator{}
			srv := rpcpkg.NewAIServer("k", nil, "gemini", gen, nil)
			req := connect.NewRequest(&blogv1.DraftSupportRequest{Prompt: tt.prompt, CurrentBody: tt.body})
			adminKeyHeader(req.Header())

			_, err := srv.DraftSupport(context.Background(), req)

			if tt.wantCode == 0 {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
			} else if connect.CodeOf(err) != tt.wantCode {
				t.Fatalf("code = %v, want %v (err = %v)", connect.CodeOf(err), tt.wantCode, err)
			}
			if got := gen.calls > 0; got != tt.wantGenCalled {
				t.Fatalf("generator called = %v, want %v", got, tt.wantGenCalled)
			}
		})
	}
}
