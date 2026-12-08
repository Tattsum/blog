package mysql

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

type SessionStore struct {
	db *sql.DB
}

func NewSessionStore(db *sql.DB) *SessionStore { return &SessionStore{db: db} }

func (s *SessionStore) Create(ctx context.Context, userID string, expiresAt time.Time) (string, error) {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM admin_sessions WHERE expires_at <= UTC_TIMESTAMP(6) ORDER BY expires_at LIMIT 100"); err != nil {
		return "", fmt.Errorf("purge expired admin sessions: %w", err)
	}
	token := rand.Text()
	hash := sha256.Sum256([]byte(token))
	_, err := s.db.ExecContext(ctx, "INSERT INTO admin_sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)", hash[:], userID, expiresAt.UTC().Format(time.DateTime+".000000"))
	if err != nil {
		return "", fmt.Errorf("insert admin session: %w", err)
	}
	return token, nil
}

func (s *SessionStore) Get(ctx context.Context, token string) (string, error) {
	hash := sha256.Sum256([]byte(token))
	var userID string
	err := s.db.QueryRowContext(ctx, "SELECT user_id FROM admin_sessions WHERE token_hash = ? AND expires_at > UTC_TIMESTAMP(6)", hash[:]).Scan(&userID)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("get admin session: %w", err)
	}
	return userID, nil
}

func (s *SessionStore) Delete(ctx context.Context, token string) error {
	hash := sha256.Sum256([]byte(token))
	if _, err := s.db.ExecContext(ctx, "DELETE FROM admin_sessions WHERE token_hash = ?", hash[:]); err != nil {
		return fmt.Errorf("delete admin session: %w", err)
	}
	return nil
}

func (s *SessionStore) DeleteAllForUser(ctx context.Context, userID string) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM admin_sessions WHERE user_id = ?", userID); err != nil {
		return fmt.Errorf("delete admin sessions of user: %w", err)
	}
	return nil
}
