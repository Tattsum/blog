package ai_test

import (
	"context"
	"testing"

	"github.com/Tattsum/blog/backend/internal/application/ai"
)

func TestNewVertexGemini_nilClient(t *testing.T) {
	if g := ai.NewVertexGemini(nil); g != nil {
		t.Fatal("expected nil when client is nil")
	}
}

func TestVertexGemini_GenerateText_nilReceiverSafe(t *testing.T) {
	var g *ai.VertexGemini
	_, err := g.GenerateText(context.Background(), "x")
	if err != nil {
		t.Fatal("nil receiver should not error")
	}
}
