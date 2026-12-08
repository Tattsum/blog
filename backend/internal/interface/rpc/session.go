package rpc

import (
	"context"
	"time"

	"github.com/Tattsum/blog/backend/internal/domain/repository"
)

type SessionStore interface {
	Create(ctx context.Context, credentials repository.VerifiedCredentials, expiresAt time.Time) (string, error)
	ChangePassword(ctx context.Context, credentials repository.VerifiedCredentials, currentToken, newPassword string, expiresAt time.Time) (string, error)
	Get(ctx context.Context, token string) (userID string, err error)
	Delete(ctx context.Context, token string) error
}
