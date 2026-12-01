package rpc_test

import (
	"context"
	"database/sql"
	"fmt"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"connectrpc.com/connect"
	"github.com/Tattsum/blog/backend/internal/infrastructure/mysql"
	"github.com/Tattsum/blog/backend/internal/interface/rpc"
	blogv1 "github.com/Tattsum/blog/gen/blog/v1"
	"github.com/Tattsum/blog/gen/blog/v1/blogv1connect"
	"github.com/google/uuid"
)

func TestListTagsBySlugWithMySQL(t *testing.T) {
	dsn := os.Getenv("BLOG_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("BLOG_TEST_MYSQL_DSN is not set")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	clientFor := func(t *testing.T, pool *sql.DB) blogv1connect.TagServiceClient {
		t.Helper()
		_, handler := blogv1connect.NewTagServiceHandler(rpc.NewTagServer(mysql.NewTagRepository(pool), "", nil))
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)
		return blogv1connect.NewTagServiceClient(server.Client(), server.URL, connect.WithProtoJSON())
	}
	client := clientFor(t, db)
	prefix := "tag-" + uuid.NewString() + "-"
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM tags WHERE slug LIKE ?", prefix+"%"); err != nil {
			t.Error(err)
		}
	})
	var lastSlug string
	for index := range 21 {
		lastSlug = fmt.Sprintf("%s%02d", prefix, index)
		if _, err := db.ExecContext(t.Context(), "INSERT INTO tags (id,name,slug) VALUES (?,?,?)", uuid.NewString(), lastSlug, lastSlug); err != nil {
			t.Fatal(err)
		}
	}
	first, err := client.ListTags(t.Context(), connect.NewRequest(&blogv1.ListTagsRequest{}))
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Msg.Tags) != 20 {
		t.Fatalf("default page size = %d", len(first.Msg.Tags))
	}
	for _, item := range first.Msg.Tags {
		if item.Slug == lastSlug {
			t.Fatalf("fixture slug %q was already on the first page", lastSlug)
		}
	}
	for _, tt := range []struct {
		name  string
		slug  string
		page  int32
		total int32
		count int
	}{
		{name: "slug beyond the first page", slug: lastSlug, total: 1, count: 1},
		{name: "unknown slug", slug: uuid.NewString()},
		{name: "partial slug", slug: prefix},
		{name: "different letter case", slug: strings.ToUpper(lastSlug)},
		{name: "second page of a single match", slug: lastSlug, page: 2, total: 1},
	} {
		t.Run(tt.name, func(t *testing.T) {
			res, err := client.ListTags(t.Context(), connect.NewRequest(&blogv1.ListTagsRequest{Slug: tt.slug, Page: tt.page}))
			if err != nil {
				t.Fatal(err)
			}
			if res.Msg.TotalCount != tt.total || len(res.Msg.Tags) != tt.count || (tt.count == 1 && res.Msg.Tags[0].Slug != tt.slug) {
				t.Fatalf("response = %v", res.Msg)
			}
		})
	}
	t.Run("storage failure returns an error", func(t *testing.T) {
		closedPool, err := sql.Open("mysql", dsn)
		if err != nil {
			t.Fatal(err)
		}
		if err := closedPool.Close(); err != nil {
			t.Fatal(err)
		}
		failing := clientFor(t, closedPool)
		_, err = failing.ListTags(t.Context(), connect.NewRequest(&blogv1.ListTagsRequest{Slug: lastSlug}))
		if connect.CodeOf(err) != connect.CodeInternal {
			t.Fatalf("error = %v", err)
		}
	})
}
