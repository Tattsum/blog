package mysql

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Tattsum/blog/backend/internal/domain/repository"
	"github.com/Tattsum/blog/backend/internal/domain/user"
	"golang.org/x/crypto/bcrypt"
)

type UserRepository struct {
	db *sql.DB
}

func NewUserRepository(db *sql.DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) GetByID(ctx context.Context, id string) (*user.User, error) {
	var u user.User
	var email string
	err := r.db.QueryRowContext(ctx, `SELECT id, email, display_name FROM users WHERE id = ?`, id).Scan(
		&u.ID, &email, &u.DisplayName,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	u.Email = user.Email(email)
	return &u, nil
}

func (r *UserRepository) GetByEmail(ctx context.Context, email user.Email) (*user.User, error) {
	var u user.User
	var emailStr string
	err := r.db.QueryRowContext(ctx, `SELECT id, email, display_name FROM users WHERE email = ?`, email.String()).Scan(
		&u.ID, &emailStr, &u.DisplayName,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	u.Email = user.Email(emailStr)
	return &u, nil
}

func (r *UserRepository) VerifyCredentials(ctx context.Context, email user.Email, plainPassword string) (*repository.VerifiedCredentials, error) {
	var credentials repository.VerifiedCredentials
	err := r.db.QueryRowContext(ctx, `SELECT id, password_hash FROM users WHERE email = ?`, email.String()).Scan(&credentials.UserID, &credentials.PasswordHash)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword([]byte(credentials.PasswordHash), []byte(plainPassword)); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return nil, nil
		}
		return nil, err
	}
	return &credentials, nil
}

func (r *UserRepository) UpdateDisplayName(ctx context.Context, id, displayName string) (*user.User, error) {
	if _, err := r.db.ExecContext(ctx, `UPDATE users SET display_name = ? WHERE id = ?`, displayName, id); err != nil {
		return nil, err
	}
	u, err := r.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if u == nil {
		return nil, repository.ErrUserNotFound
	}
	return u, nil
}
