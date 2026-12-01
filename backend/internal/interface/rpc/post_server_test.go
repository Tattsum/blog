package rpc_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/Tattsum/blog/backend/internal/domain/post"
	"github.com/Tattsum/blog/backend/internal/domain/repository"
	rpcpkg "github.com/Tattsum/blog/backend/internal/interface/rpc"
	blogv1 "github.com/Tattsum/blog/gen/blog/v1"
)

const postServerTestPostID = "post-1"

type postServerFakeRepo struct {
	repository.PostRepository

	stored        *post.Post
	updateErr     error
	createErr     error
	createCalls   int
	updateCalls   int
	gotExpectedAt *time.Time
}

func newPostServerFakeRepo() *postServerFakeRepo {
	at := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	return &postServerFakeRepo{stored: &post.Post{
		ID:           postServerTestPostID,
		Title:        "元のタイトル",
		Slug:         "original-slug",
		BodyMarkdown: "元の本文",
		Status:       post.StatusDraft,
		CreatedAt:    at,
		UpdatedAt:    at,
	}}
}

func (r *postServerFakeRepo) Create(_ context.Context, p *post.Post) error {
	r.createCalls++
	if r.createErr != nil {
		return r.createErr
	}
	return nil
}

func (r *postServerFakeRepo) Update(_ context.Context, _ string, expectedUpdatedAt *time.Time, change func(*post.Post, time.Time) error) (*post.Post, error) {
	r.updateCalls++
	r.gotExpectedAt = expectedUpdatedAt
	if r.updateErr != nil {
		return nil, r.updateErr
	}
	updated := *r.stored
	if err := change(&updated, time.Date(2026, 6, 7, 8, 9, 10, 0, time.UTC)); err != nil {
		return nil, err
	}
	return &updated, nil
}

func newPostServerForTest(repo *postServerFakeRepo) *rpcpkg.PostServer {
	return rpcpkg.NewPostServer(repo, "test-key", nil, "gemini", nil, nil)
}

func postServerTagIDs(n int) []string {
	ids := make([]string, n)
	for i := range ids {
		ids[i] = fmt.Sprintf("tag-%d", i)
	}
	return ids
}

type postServerInput struct {
	title, slug, body, summary, thumbnailURL string
	tagIDs                                   []string
}

func validPostServerInput() postServerInput {
	return postServerInput{
		title: "タイトル",
		slug:  "valid-slug",
		body:  "本文",
	}
}

func postServerCreate(srv *rpcpkg.PostServer, in postServerInput) error {
	_, err := srv.CreatePost(context.Background(), adminRequest(&blogv1.CreatePostRequest{
		Title:        in.title,
		Slug:         in.slug,
		BodyMarkdown: in.body,
		Summary:      in.summary,
		ThumbnailUrl: in.thumbnailURL,
		TagIds:       in.tagIDs,
	}))
	return err
}

func postServerUpdate(srv *rpcpkg.PostServer, in postServerInput) error {
	_, err := srv.UpdatePost(context.Background(), adminRequest(&blogv1.UpdatePostRequest{
		Id:            postServerTestPostID,
		Title:         &in.title,
		Slug:          &in.slug,
		BodyMarkdown:  &in.body,
		Summary:       &in.summary,
		ThumbnailUrl:  &in.thumbnailURL,
		TagIds:        in.tagIDs,
		ReplaceTagIds: true,
	}))
	return err
}

func assertPostServerCode(t *testing.T, err error, want connect.Code) {
	t.Helper()
	if want == 0 {
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		return
	}
	if err == nil {
		t.Fatalf("code = ok, want %v", want)
	}
	if got := connect.CodeOf(err); got != want {
		t.Fatalf("code = %v, want %v (err = %v)", got, want, err)
	}
}

func TestPostServer_inputValidationBoundaries(t *testing.T) {
	tests := []struct {
		name     string
		mutate   func(*postServerInput)
		wantCode connect.Code
	}{
		{"title_120_runes_is_accepted", func(in *postServerInput) { in.title = strings.Repeat("あ", 120) }, 0},
		{"title_121_runes_is_rejected", func(in *postServerInput) { in.title = strings.Repeat("あ", 121) }, connect.CodeInvalidArgument},
		{"title_blank_is_rejected", func(in *postServerInput) { in.title = "   " }, connect.CodeInvalidArgument},
		{"summary_300_runes_is_accepted", func(in *postServerInput) { in.summary = strings.Repeat("あ", 300) }, 0},
		{"summary_301_runes_is_rejected", func(in *postServerInput) { in.summary = strings.Repeat("あ", 301) }, connect.CodeInvalidArgument},
		{"body_100000_runes_is_accepted", func(in *postServerInput) { in.body = strings.Repeat("あ", 100_000) }, 0},
		{"body_100001_runes_is_rejected", func(in *postServerInput) { in.body = strings.Repeat("あ", 100_001) }, connect.CodeInvalidArgument},
		{"tags_50_is_accepted", func(in *postServerInput) { in.tagIDs = postServerTagIDs(50) }, 0},
		{"tags_51_is_rejected", func(in *postServerInput) { in.tagIDs = postServerTagIDs(51) }, connect.CodeInvalidArgument},
		{"tag_id_36_runes_is_accepted", func(in *postServerInput) { in.tagIDs = []string{strings.Repeat("a", 36)} }, 0},
		{"tag_id_37_runes_is_rejected", func(in *postServerInput) { in.tagIDs = []string{strings.Repeat("a", 37)} }, connect.CodeInvalidArgument},
		{"tag_id_empty_is_rejected", func(in *postServerInput) { in.tagIDs = []string{"a", ""} }, connect.CodeInvalidArgument},
		{"tag_ids_duplicated_is_rejected", func(in *postServerInput) { in.tagIDs = []string{"a", "b", "a"} }, connect.CodeInvalidArgument},
		{"thumbnail_https_is_accepted", func(in *postServerInput) { in.thumbnailURL = "https://example.com/a.png" }, 0},
		{"thumbnail_http_is_accepted", func(in *postServerInput) { in.thumbnailURL = "http://example.com/a.png" }, 0},
		{"thumbnail_ftp_is_rejected", func(in *postServerInput) { in.thumbnailURL = "ftp://example.com/a.png" }, connect.CodeInvalidArgument},
		{"thumbnail_javascript_scheme_is_rejected", func(in *postServerInput) { in.thumbnailURL = "javascript:alert(1)" }, connect.CodeInvalidArgument},
		{"thumbnail_without_scheme_is_rejected", func(in *postServerInput) { in.thumbnailURL = "example.com/a.png" }, connect.CodeInvalidArgument},
		{"slug_80_chars_is_accepted", func(in *postServerInput) { in.slug = strings.Repeat("a", 80) }, 0},
		{"slug_81_chars_is_rejected", func(in *postServerInput) { in.slug = strings.Repeat("a", 81) }, connect.CodeInvalidArgument},
		{"slug_with_hyphen_and_underscore_separators_is_accepted", func(in *postServerInput) { in.slug = "a-b_c1" }, 0},
		{"slug_with_uppercase_is_rejected", func(in *postServerInput) { in.slug = "Bad-Slug" }, connect.CodeInvalidArgument},
		{"slug_with_leading_hyphen_is_rejected", func(in *postServerInput) { in.slug = "-bad" }, connect.CodeInvalidArgument},
		{"slug_with_consecutive_hyphens_is_rejected", func(in *postServerInput) { in.slug = "bad--slug" }, connect.CodeInvalidArgument},
		{"slug_with_space_is_rejected", func(in *postServerInput) { in.slug = "bad slug" }, connect.CodeInvalidArgument},
	}

	rpcs := []struct {
		name string
		call func(*rpcpkg.PostServer, postServerInput) error
	}{
		{"CreatePost", postServerCreate},
		{"UpdatePost", postServerUpdate},
	}

	for _, rpc := range rpcs {
		for _, tt := range tests {
			t.Run(rpc.name+"/"+tt.name, func(t *testing.T) {
				repo := newPostServerFakeRepo()
				in := validPostServerInput()
				tt.mutate(&in)

				err := rpc.call(newPostServerForTest(repo), in)

				assertPostServerCode(t, err, tt.wantCode)
			})
		}
	}
}

func TestPostServer_invalidCreateDoesNotReachRepository(t *testing.T) {
	repo := newPostServerFakeRepo()
	in := validPostServerInput()
	in.title = strings.Repeat("あ", 121)

	err := postServerCreate(newPostServerForTest(repo), in)

	assertPostServerCode(t, err, connect.CodeInvalidArgument)
	if repo.createCalls != 0 {
		t.Fatalf("repository Create calls = %d, want 0", repo.createCalls)
	}
}

func TestPostServer_repositoryErrorsMapToRPCCodes(t *testing.T) {
	tests := []struct {
		name     string
		repoErr  error
		wantCode connect.Code
	}{
		{"post_not_found_becomes_NotFound", repository.ErrPostNotFound, connect.CodeNotFound},
		{"post_changed_becomes_Aborted", repository.ErrPostChanged, connect.CodeAborted},
		{"invalid_tags_becomes_InvalidArgument", repository.ErrInvalidTags, connect.CodeInvalidArgument},
		{"slug_taken_becomes_AlreadyExists", repository.ErrSlugTaken, connect.CodeAlreadyExists},
		{"wrapped_post_changed_becomes_Aborted", fmt.Errorf("update: %w", repository.ErrPostChanged), connect.CodeAborted},
		{"unknown_error_becomes_Internal", errors.New("db down"), connect.CodeInternal},
	}

	rpcs := []struct {
		name string
		call func(*rpcpkg.PostServer) error
	}{
		{"UpdatePost", func(srv *rpcpkg.PostServer) error { return postServerUpdate(srv, validPostServerInput()) }},
		{"PublishPost", func(srv *rpcpkg.PostServer) error {
			_, err := srv.PublishPost(context.Background(), adminRequest(&blogv1.PublishPostRequest{Id: postServerTestPostID}))
			return err
		}},
	}

	for _, rpc := range rpcs {
		for _, tt := range tests {
			t.Run(rpc.name+"/"+tt.name, func(t *testing.T) {
				repo := newPostServerFakeRepo()
				repo.updateErr = tt.repoErr

				err := rpc.call(newPostServerForTest(repo))

				assertPostServerCode(t, err, tt.wantCode)
			})
		}
	}
}

func TestPostServer_createMapsRepositoryErrorsToRPCCodes(t *testing.T) {
	tests := []struct {
		name     string
		repoErr  error
		wantCode connect.Code
	}{
		{"slug_taken_becomes_AlreadyExists", repository.ErrSlugTaken, connect.CodeAlreadyExists},
		{"invalid_tags_becomes_InvalidArgument", repository.ErrInvalidTags, connect.CodeInvalidArgument},
		{"unknown_error_becomes_Internal", errors.New("db down"), connect.CodeInternal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newPostServerFakeRepo()
			repo.createErr = tt.repoErr

			err := postServerCreate(newPostServerForTest(repo), validPostServerInput())

			assertPostServerCode(t, err, tt.wantCode)
		})
	}
}

func TestPostServer_expectedUpdatedAt(t *testing.T) {
	const valid = "2026-01-02T03:04:05.123456Z"
	validTime := time.Date(2026, 1, 2, 3, 4, 5, 123456000, time.UTC)

	tests := []struct {
		name         string
		expected     string
		wantCode     connect.Code
		wantRepoCall bool
	}{
		{"rfc3339_with_fraction_reaches_repository", valid, 0, true},
		{"rfc3339_without_fraction_reaches_repository", "2026-01-02T03:04:05Z", 0, true},
		{"date_only_is_rejected", "2026-01-02", connect.CodeInvalidArgument, false},
		{"free_text_is_rejected", "yesterday", connect.CodeInvalidArgument, false},
		{"empty_string_is_rejected", "", connect.CodeInvalidArgument, false},
	}

	rpcs := []struct {
		name string
		call func(*rpcpkg.PostServer, string) error
	}{
		{"UpdatePost", func(srv *rpcpkg.PostServer, expected string) error {
			title := "新しいタイトル"
			_, err := srv.UpdatePost(context.Background(), adminRequest(&blogv1.UpdatePostRequest{
				Id: postServerTestPostID, Title: &title, ExpectedUpdatedAt: &expected,
			}))
			return err
		}},
		{"PublishPost", func(srv *rpcpkg.PostServer, expected string) error {
			_, err := srv.PublishPost(context.Background(), adminRequest(&blogv1.PublishPostRequest{
				Id: postServerTestPostID, ExpectedUpdatedAt: &expected,
			}))
			return err
		}},
	}

	for _, rpc := range rpcs {
		for _, tt := range tests {
			t.Run(rpc.name+"/"+tt.name, func(t *testing.T) {
				repo := newPostServerFakeRepo()

				err := rpc.call(newPostServerForTest(repo), tt.expected)

				assertPostServerCode(t, err, tt.wantCode)
				if got := repo.updateCalls > 0; got != tt.wantRepoCall {
					t.Fatalf("repository Update called = %v, want %v", got, tt.wantRepoCall)
				}
				if tt.wantRepoCall {
					if repo.gotExpectedAt == nil {
						t.Fatal("repository received no expected_updated_at")
					}
					if tt.expected == valid && !repo.gotExpectedAt.Equal(validTime) {
						t.Fatalf("expected_updated_at = %v, want %v", repo.gotExpectedAt, validTime)
					}
				}
			})
		}
	}
}

func TestPostServer_writeRPCsRequireAdminCredentials(t *testing.T) {
	rpcs := []struct {
		name string
		call func(*rpcpkg.PostServer) error
	}{
		{"CreatePost", func(srv *rpcpkg.PostServer) error {
			_, err := srv.CreatePost(context.Background(), connect.NewRequest(&blogv1.CreatePostRequest{Title: "t", Slug: "s"}))
			return err
		}},
		{"UpdatePost", func(srv *rpcpkg.PostServer) error {
			_, err := srv.UpdatePost(context.Background(), connect.NewRequest(&blogv1.UpdatePostRequest{Id: postServerTestPostID}))
			return err
		}},
		{"PublishPost", func(srv *rpcpkg.PostServer) error {
			_, err := srv.PublishPost(context.Background(), connect.NewRequest(&blogv1.PublishPostRequest{Id: postServerTestPostID}))
			return err
		}},
	}

	for _, rpc := range rpcs {
		t.Run(rpc.name+"/without_credentials_is_PermissionDenied_and_repository_untouched", func(t *testing.T) {
			repo := newPostServerFakeRepo()

			err := rpc.call(newPostServerForTest(repo))

			assertPostServerCode(t, err, connect.CodePermissionDenied)
			if repo.createCalls != 0 || repo.updateCalls != 0 {
				t.Fatalf("repository touched: create=%d update=%d", repo.createCalls, repo.updateCalls)
			}
		})
	}
}
