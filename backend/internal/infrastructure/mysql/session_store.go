package mysql

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/Tattsum/blog/backend/internal/domain/repository"
	"golang.org/x/crypto/bcrypt"
)

type SessionStore struct {
	db *sql.DB
}

func NewSessionStore(db *sql.DB) *SessionStore { return &SessionStore{db: db} }

func (s *SessionStore) beginSessionTx(ctx context.Context) (*sql.Tx, error) {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM admin_sessions WHERE expires_at <= UTC_TIMESTAMP(6) ORDER BY expires_at LIMIT 100"); err != nil {
		return nil, fmt.Errorf("purge expired admin sessions: %w", err)
	}
	return s.db.BeginTx(ctx, nil)
}

func (s *SessionStore) Create(ctx context.Context, credentials repository.VerifiedCredentials, expiresAt time.Time) (string, error) {
	tx, err := s.beginSessionTx(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	var passwordHash string
	err = tx.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE id = ? FOR SHARE", credentials.UserID).Scan(&passwordHash)
	if errors.Is(err, sql.ErrNoRows) {
		return "", repository.ErrAuthenticationExpired
	}
	if err != nil {
		return "", fmt.Errorf("read current credentials: %w", err)
	}
	if passwordHash != credentials.PasswordHash {
		return "", repository.ErrAuthenticationExpired
	}
	return commitNewSession(ctx, tx, credentials.UserID, expiresAt)
}

func (s *SessionStore) ChangePassword(ctx context.Context, credentials repository.VerifiedCredentials, currentToken, newPassword string, expiresAt time.Time) (string, error) {
	newHash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	tx, err := s.beginSessionTx(ctx)
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := tx.ExecContext(ctx, "UPDATE users SET password_hash = ? WHERE id = ? AND CAST(password_hash AS BINARY) = ?", newHash, credentials.UserID, credentials.PasswordHash)
	if err != nil {
		return "", fmt.Errorf("update password: %w", err)
	}
	if err := requireAffectedRow(result); err != nil {
		return "", err
	}
	currentTokenHash := sha256.Sum256([]byte(currentToken))
	result, err = tx.ExecContext(ctx, "DELETE FROM admin_sessions WHERE token_hash = ? AND user_id = ? AND expires_at > UTC_TIMESTAMP(6)", currentTokenHash[:], credentials.UserID)
	if err != nil {
		return "", fmt.Errorf("revoke current session: %w", err)
	}
	if err := requireAffectedRow(result); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM admin_sessions WHERE user_id = ?", credentials.UserID); err != nil {
		return "", fmt.Errorf("revoke other sessions: %w", err)
	}
	return commitNewSession(ctx, tx, credentials.UserID, expiresAt)
}

func requireAffectedRow(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return repository.ErrAuthenticationExpired
	}
	return nil
}

func commitNewSession(ctx context.Context, tx *sql.Tx, userID string, expiresAt time.Time) (string, error) {
	token := rand.Text()
	hash := sha256.Sum256([]byte(token))
	_, err := tx.ExecContext(ctx, "INSERT INTO admin_sessions (token_hash, user_id, expires_at) VALUES (?, ?, ?)", hash[:], userID, expiresAt.UTC().Format(time.DateTime+".000000"))
	if err != nil {
		return "", fmt.Errorf("insert admin session: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return "", fmt.Errorf("commit admin session: %w", err)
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
