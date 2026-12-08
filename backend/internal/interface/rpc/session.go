package rpc

import (
	"context"
	"time"
)

type SessionStore interface {
	Create(ctx context.Context, userID string, expiresAt time.Time) (string, error)
	Get(ctx context.Context, token string) (userID string, err error)
	Delete(ctx context.Context, token string) error
	DeleteAllForUser(ctx context.Context, userID string) error
}
