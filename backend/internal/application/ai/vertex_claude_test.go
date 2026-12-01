package ai_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/Tattsum/blog/backend/internal/application/ai"
)

func TestNewVertexClaude_requiresProjectRegion(t *testing.T) {
	_, err := ai.NewVertexClaude(context.Background(), "", "us-central1", "")
	if err == nil {
		t.Fatal("expected error without project")
	}
	_, err = ai.NewVertexClaude(context.Background(), "p", "", "")
	if err == nil {
		t.Fatal("expected error without region")
	}
}

func TestClaudeGenerateTextSendsEntirePrompt(t *testing.T) {
	prompt := strings.Repeat("文", 100_000) + "末尾"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Messages []struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Messages) != 1 || len(req.Messages[0].Content) != 1 || req.Messages[0].Content[0].Text != prompt {
			t.Error("Claude request did not include the entire prompt")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"type":"message","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer server.Close()
	client := anthropic.NewClient(option.WithBaseURL(server.URL), option.WithAPIKey("test"), option.WithHTTPClient(server.Client()))
	out, err := ai.NewVertexClaudeWithClient(client).GenerateText(t.Context(), prompt)
	if err != nil || out != "ok" {
		t.Fatalf("GenerateText = %q, %v", out, err)
	}
}
