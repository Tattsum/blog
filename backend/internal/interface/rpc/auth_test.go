package rpc_test

import (
	"testing"

	"github.com/Tattsum/blog/backend/internal/interface/rpc"
)

func TestSlugify(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"Hello World", "hello-world"},
		{"  trim  spaces  ", "trim-spaces"},
		{"UPPERCASE", "uppercase"},
		{"Already-slug", "already-slug"},
		{"", ""},
		{"a", "a"},
		{"---", ""},
		{"Hello   World", "hello-world"},
		{"日本語", "ri-ben-yu"},
		{"Go 1.21", "go-121"},
	}
	for _, tt := range tests {
		got := rpc.Slugify(tt.in)
		if got != tt.want {
			t.Errorf("Slugify(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
