package vertexai_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"google.golang.org/genai"

	"github.com/Tattsum/blog/backend/internal/infrastructure/vertexai"
)

func TestNew_requiresProject(t *testing.T) {
	_, err := vertexai.New(context.Background(), vertexai.Config{})
	if err == nil {
		t.Fatal("expected error when project empty")
	}
}

func TestGenerateTextSendsEntirePrompt(t *testing.T) {
	prompt := strings.Repeat("文", 100_000) + "末尾"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Contents []genai.Content `json:"contents"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil || len(req.Contents) != 1 || len(req.Contents[0].Parts) != 1 || req.Contents[0].Parts[0].Text != prompt {
			t.Error("Gemini request did not include the entire prompt")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`))
	}))
	defer server.Close()
	client, err := genai.NewClient(t.Context(), &genai.ClientConfig{
		Backend: genai.BackendVertexAI, Project: "test", Location: "us",
		HTTPClient: server.Client(), HTTPOptions: genai.HTTPOptions{BaseURL: server.URL},
	})
	if err != nil {
		t.Fatal(err)
	}
	out, err := vertexai.NewClientWithGenAI(client).GenerateText(t.Context(), prompt)
	if err != nil || out != "ok" {
		t.Fatalf("GenerateText = %q, %v", out, err)
	}
}
