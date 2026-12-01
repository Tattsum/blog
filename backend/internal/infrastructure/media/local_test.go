package media_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Tattsum/blog/backend/internal/infrastructure/media"
)

func TestLocalStorage_Put(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		baseURL     string
		key         string
		wantURL     string
		wantFileKey string
	}{
		{name: "baseURLなしは相対パスを返す", key: "a.png", wantURL: "/uploads/a.png", wantFileKey: "a.png"},
		{name: "baseURLの末尾スラッシュは除かれる", baseURL: "https://example.com/", key: "a.png", wantURL: "https://example.com/uploads/a.png", wantFileKey: "a.png"},
		{name: "スラッシュを含むキーはファイル名だけに縛られる", key: "../../escape.png", wantURL: "/uploads/escape.png", wantFileKey: "escape.png"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(t.TempDir(), "uploads")
			storage, err := media.NewLocalStorage(dir, tt.baseURL)
			if err != nil {
				t.Fatalf("NewLocalStorage: %v", err)
			}
			gotURL, err := storage.Put(context.Background(), tt.key, "image/png", strings.NewReader("body"))
			if err != nil {
				t.Fatalf("Put: %v", err)
			}
			if gotURL != tt.wantURL {
				t.Errorf("url = %q, want %q", gotURL, tt.wantURL)
			}
			got, err := os.ReadFile(filepath.Join(storage.Dir(), tt.wantFileKey))
			if err != nil {
				t.Fatalf("read stored file: %v", err)
			}
			if string(got) != "body" {
				t.Errorf("stored body = %q, want %q", got, "body")
			}
		})
	}
}

func TestNewLocalStorage_DirectoryPermission(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "uploads")
	if _, err := media.NewLocalStorage(dir, ""); err != nil {
		t.Fatalf("NewLocalStorage: %v", err)
	}
	info, err := os.Stat(dir)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if perm := info.Mode().Perm(); perm&0o027 != 0 {
		t.Errorf("perm = %o, want no group-write and no other access", perm)
	}
}
