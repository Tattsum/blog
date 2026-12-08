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

func (r *UserRepository) VerifyCredentials(ctx context.Context, email user.Email, plainPassword string) (*user.User, error) {
	var u user.User
	var emailStr string
	var passwordHash []byte
	err := r.db.QueryRowContext(ctx, `SELECT id, email, display_name, password_hash FROM users WHERE email = ?`, email.String()).Scan(
		&u.ID, &emailStr, &u.DisplayName, &passwordHash,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	if err := bcrypt.CompareHashAndPassword(passwordHash, []byte(plainPassword)); err != nil {
		if errors.Is(err, bcrypt.ErrMismatchedHashAndPassword) {
			return nil, nil
		}
		return nil, err
	}
	u.Email = user.Email(emailStr)
	return &u, nil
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

func (r *UserRepository) UpdatePassword(ctx context.Context, id, plainPassword string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(plainPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	res, err := r.db.ExecContext(ctx, `UPDATE users SET password_hash = ? WHERE id = ?`, hash, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return repository.ErrUserNotFound
	}
	return nil
}
