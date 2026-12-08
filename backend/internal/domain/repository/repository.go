package repository

import (
	"context"
	"errors"
	"time"

	"github.com/Tattsum/blog/backend/internal/domain/post"
	"github.com/Tattsum/blog/backend/internal/domain/tag"
	"github.com/Tattsum/blog/backend/internal/domain/user"
)

type ListPostsFilter struct {
	Status   post.Status
	Page     int32
	PageSize int32
	TagID    string
	Query    string
	OmitBody bool
}

var (
	ErrPostNotFound = errors.New("post not found")
	ErrPostChanged  = errors.New("post has changed since it was loaded")
	ErrSlugTaken    = errors.New("slug is already in use")
	ErrInvalidTags  = errors.New("tag IDs must identify existing, distinct tags")
)

type PostRepository interface {
	Create(ctx context.Context, p *post.Post) error
	GetByID(ctx context.Context, id string) (*post.Post, error)
	GetBySlug(ctx context.Context, slug post.Slug) (*post.Post, error)
	List(ctx context.Context, filter ListPostsFilter) ([]*post.Post, int64, error)
	Update(ctx context.Context, id string, expectedUpdatedAt *time.Time, change func(*post.Post, time.Time) error) (*post.Post, error)
	Delete(ctx context.Context, id string) error
}

type TagRepository interface {
	Create(ctx context.Context, t *tag.Tag) error
	GetByID(ctx context.Context, id string) (*tag.Tag, error)
	GetBySlug(ctx context.Context, slug tag.Slug) (*tag.Tag, error)
	List(ctx context.Context, page, pageSize int32) ([]*tag.Tag, int64, error)
	Delete(ctx context.Context, id string) error
}

type UserRepository interface {
	GetByID(ctx context.Context, id string) (*user.User, error)
	GetByEmail(ctx context.Context, email user.Email) (*user.User, error)
	VerifyCredentials(ctx context.Context, email user.Email, plainPassword string) (*user.User, error)
	UpdateDisplayName(ctx context.Context, id, displayName string) (*user.User, error)
	UpdatePassword(ctx context.Context, id, plainPassword string) error
}

var ErrUserNotFound = errors.New("user not found")

type Clock interface {
	Now() time.Time
}
