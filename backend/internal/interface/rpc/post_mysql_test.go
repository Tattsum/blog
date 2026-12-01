package rpc_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	"connectrpc.com/connect"
	"github.com/Tattsum/blog/backend/internal/infrastructure/mysql"
	"github.com/Tattsum/blog/backend/internal/interface/rpc"
	blogv1 "github.com/Tattsum/blog/gen/blog/v1"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
)

func adminRequest[T any](msg *T) *connect.Request[T] {
	req := connect.NewRequest(msg)
	req.Header().Set("X-Admin-Key", "test-key")
	return req
}

func TestPostEditsWithMySQL(t *testing.T) {
	dsn := os.Getenv("BLOG_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("BLOG_TEST_MYSQL_DSN is not set")
	}
	ctx := t.Context()
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	server := rpc.NewPostServer(mysql.NewPostRepository(db), "test-key", nil, "", nil, nil)

	tagID := uuid.NewString()
	if _, err := db.ExecContext(ctx, "INSERT INTO tags (id,name,slug) VALUES (?,?,?)", tagID, tagID, tagID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM tags WHERE id=?", tagID); err != nil {
			t.Error(err)
		}
	})

	newRequest := func() *blogv1.CreatePostRequest {
		slug := uuid.NewString()
		t.Cleanup(func() {
			if _, err := db.ExecContext(context.Background(), "DELETE FROM posts WHERE slug=?", slug); err != nil {
				t.Error(err)
			}
		})
		return &blogv1.CreatePostRequest{Title: slug, Slug: slug, BodyMarkdown: "body-" + slug, TagIds: []string{tagID}, ThumbnailUrl: "https://example.com/post.jpg"}
	}
	create := func(t *testing.T) *blogv1.Post {
		t.Helper()
		res, err := server.CreatePost(ctx, adminRequest(newRequest()))
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg.Post
	}
	read := func(t *testing.T, id string) *blogv1.Post {
		t.Helper()
		res, err := server.GetPost(ctx, adminRequest(&blogv1.GetPostRequest{Id: id}))
		if err != nil {
			t.Fatal(err)
		}
		return res.Msg.Post
	}

	t.Run("unknown tag rolls back the entire create and leaves the slug available", func(t *testing.T) {
		req := newRequest()
		req.TagIds = append(req.TagIds, uuid.NewString())
		if _, err := server.CreatePost(ctx, adminRequest(req)); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("create error = %v", err)
		}
		req.TagIds = []string{tagID}
		if _, err := server.CreatePost(ctx, adminRequest(req)); err != nil {
			t.Fatalf("retry with the same slug: %v", err)
		}
	})
	t.Run("failed update preserves content revision and tag membership", func(t *testing.T) {
		p := create(t)
		revision := p.UpdatedAt
		if _, err := server.UpdatePost(ctx, adminRequest(&blogv1.UpdatePostRequest{
			Id: p.Id, ExpectedUpdatedAt: &revision, Title: proto.String("new title"), TagIds: []string{uuid.NewString()},
		})); connect.CodeOf(err) != connect.CodeInvalidArgument {
			t.Fatalf("update error = %v", err)
		}
		if got := read(t, p.Id); !proto.Equal(got, p) {
			t.Fatalf("post changed after rejected update: %v; want %v", got, p)
		}
	})
	t.Run("omitted tags are retained and an explicit empty replacement clears all tags", func(t *testing.T) {
		p := create(t)
		if _, err := server.UpdatePost(ctx, adminRequest(&blogv1.UpdatePostRequest{Id: p.Id, Summary: proto.String("summary")})); err != nil {
			t.Fatal(err)
		}
		if got := read(t, p.Id); len(got.TagIds) != 1 || got.TagIds[0] != tagID {
			t.Fatalf("tags after partial update = %v", got.TagIds)
		}
		if _, err := server.UpdatePost(ctx, adminRequest(&blogv1.UpdatePostRequest{
			Id: p.Id, ReplaceTagIds: true, ThumbnailUrl: proto.String(""),
		})); err != nil {
			t.Fatal(err)
		}
		if got := read(t, p.Id); len(got.TagIds) != 0 || got.ThumbnailUrl != "" {
			t.Fatalf("tags = %v, thumbnail = %q", got.TagIds, got.ThumbnailUrl)
		}
	})
	t.Run("only one writer can commit with the same editing revision", func(t *testing.T) {
		p := create(t)
		start := make(chan struct{})
		results := make(chan error, 2)
		go func() {
			<-start
			_, err := server.UpdatePost(ctx, adminRequest(&blogv1.UpdatePostRequest{Id: p.Id, ExpectedUpdatedAt: &p.UpdatedAt, Title: proto.String("edited")}))
			results <- err
		}()
		go func() {
			<-start
			_, err := server.PublishPost(ctx, adminRequest(&blogv1.PublishPostRequest{Id: p.Id, ExpectedUpdatedAt: &p.UpdatedAt}))
			results <- err
		}()
		close(start)
		first, second := <-results, <-results
		if first != nil {
			first, second = second, first
		}
		if first != nil || connect.CodeOf(second) != connect.CodeAborted {
			t.Fatalf("concurrent errors = %v, %v", first, second)
		}
		if got := read(t, p.Id); got.UpdatedAt == p.UpdatedAt {
			t.Fatal("revision was not advanced")
		}
	})
	t.Run("repository errors keep their RPC codes", func(t *testing.T) {
		p := create(t)
		other := create(t)
		missingID := uuid.NewString()
		tests := []struct {
			name string
			call func() error
			want connect.Code
		}{
			{"update to a slug used by another post is AlreadyExists", func() error {
				_, err := server.UpdatePost(ctx, adminRequest(&blogv1.UpdatePostRequest{Id: p.Id, Slug: proto.String(other.Slug)}))
				return err
			}, connect.CodeAlreadyExists},
			{"update of a missing post is NotFound", func() error {
				_, err := server.UpdatePost(ctx, adminRequest(&blogv1.UpdatePostRequest{Id: missingID, Title: proto.String("x")}))
				return err
			}, connect.CodeNotFound},
			{"publish of a missing post is NotFound", func() error {
				_, err := server.PublishPost(ctx, adminRequest(&blogv1.PublishPostRequest{Id: missingID}))
				return err
			}, connect.CodeNotFound},
		}
		for _, tt := range tests {
			t.Run(tt.name, func(t *testing.T) {
				if got := connect.CodeOf(tt.call()); got != tt.want {
					t.Fatalf("code = %v, want %v", got, tt.want)
				}
			})
		}
	})
	t.Run("legacy updates preserve concurrent edits and publication", func(t *testing.T) {
		p := create(t)
		start := make(chan struct{})
		results := make(chan error, 2)
		go func() {
			<-start
			_, err := server.UpdatePost(ctx, adminRequest(&blogv1.UpdatePostRequest{Id: p.Id, Title: proto.String("edited")}))
			results <- err
		}()
		go func() {
			<-start
			_, err := server.PublishPost(ctx, adminRequest(&blogv1.PublishPostRequest{Id: p.Id}))
			results <- err
		}()
		close(start)
		for range 2 {
			if err := <-results; err != nil {
				t.Fatal(err)
			}
		}
		if got := read(t, p.Id); got.Status != blogv1.Post_PUBLISHED || got.Title != "edited" {
			t.Fatalf("stored title %q status %v", got.Title, got.Status)
		}
	})
	t.Run("body search and tag lists support summaries while retaining legacy responses", func(t *testing.T) {
		p := create(t)
		if _, err := server.PublishPost(ctx, adminRequest(&blogv1.PublishPostRequest{Id: p.Id})); err != nil {
			t.Fatal(err)
		}
		for _, omit := range []bool{true, false} {
			want := p.BodyMarkdown
			if omit {
				want = ""
			}
			found, err := server.SearchPosts(ctx, connect.NewRequest(&blogv1.SearchPostsRequest{Query: p.BodyMarkdown, OmitBody: omit}))
			if err != nil {
				t.Fatal(err)
			}
			if len(found.Msg.Posts) != 1 || found.Msg.Posts[0].BodyMarkdown != want || found.Msg.TotalCount != 1 {
				t.Fatalf("search omit_body=%v: %v", omit, found.Msg)
			}
			list, err := server.ListPosts(ctx, connect.NewRequest(&blogv1.ListPostsRequest{TagId: tagID, OmitBody: omit}))
			if err != nil {
				t.Fatal(err)
			}
			var matched *blogv1.Post
			for _, item := range list.Msg.Posts {
				if item.Id == p.Id {
					matched = item
					break
				}
			}
			if matched == nil || matched.BodyMarkdown != want {
				t.Fatalf("list omit_body=%v: %v", omit, matched)
			}
		}
	})
}
