package mysql_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/Tattsum/blog/backend/internal/domain/repository"
	"github.com/Tattsum/blog/backend/internal/domain/user"
	"github.com/Tattsum/blog/backend/internal/infrastructure/mysql"
	"github.com/Tattsum/blog/backend/internal/interface/rpc"
	blogv1 "github.com/Tattsum/blog/gen/blog/v1"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

func TestSessionAcrossInstances(t *testing.T) {
	dsn := os.Getenv("BLOG_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set BLOG_TEST_MYSQL_DSN for the migrated test database")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	ctx := t.Context()
	id := uuid.NewString()
	email := id + "@example.invalid"
	hash, err := bcrypt.GenerateFromPassword([]byte("test-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO users (id, email, password_hash) VALUES (?, ?, ?)", id, email, hash); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := db.ExecContext(ctx, "DELETE FROM users WHERE id = ?", id); err != nil {
			t.Error(err)
		}
	}()
	first := rpc.NewAuthServer(mysql.NewUserRepository(db), mysql.NewSessionStore(db), time.Hour, nil, nil)
	secondStore := mysql.NewSessionStore(db)
	second := rpc.NewAuthServer(mysql.NewUserRepository(db), secondStore, time.Hour, nil, nil)
	login, err := first.Login(ctx, connect.NewRequest(&blogv1.LoginRequest{Email: email, Password: "test-password"}))
	if err != nil {
		t.Fatal(err)
	}
	me := connect.NewRequest(&blogv1.GetMeRequest{})
	me.Header().Set("Authorization", "Bearer "+login.Msg.SessionToken)
	profile, err := second.GetMe(ctx, me)
	if err != nil || profile.Msg.Id != id {
		t.Fatalf("GetMe from second instance failed: %v", err)
	}
	logout := connect.NewRequest(&blogv1.LogoutRequest{})
	logout.Header().Set("Authorization", me.Header().Get("Authorization"))
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := second.Logout(canceled, logout); err == nil {
		t.Fatal("Logout reported success when revocation failed")
	}
	if err := rpc.RequireAdminOrSession(canceled, "", me.Header(), secondStore); err == nil {
		t.Fatal("authenticated despite failed session lookup")
	}
	if _, err := second.Logout(ctx, logout); err != nil {
		t.Fatal(err)
	}
	if _, err := first.GetMe(ctx, me); connect.CodeOf(err) != connect.CodeUnauthenticated {
		t.Fatalf("revoked session: %v", err)
	}
	expired, err := secondStore.Create(ctx, id, time.Now().Add(-time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if userID, err := secondStore.Get(ctx, expired); err != nil || userID != "" {
		t.Fatalf("expired session: user=%q err=%v", userID, err)
	}
}

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("BLOG_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set BLOG_TEST_MYSQL_DSN for the migrated test database")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func insertTestUser(t *testing.T, db *sql.DB, password string) (id, email string) {
	t.Helper()
	id = uuid.NewString()
	email = id + "@example.invalid"
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(t.Context(), "INSERT INTO users (id, email, password_hash) VALUES (?, ?, ?)", id, email, hash); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := db.ExecContext(context.Background(), "DELETE FROM users WHERE id = ?", id); err != nil {
			t.Error(err)
		}
	})
	return id, email
}

func TestDeleteAllForUserKeepsOtherUsersSessions(t *testing.T) {
	db := openTestDB(t)
	ctx := t.Context()
	store := mysql.NewSessionStore(db)
	target, _ := insertTestUser(t, db, "test-password")
	other, _ := insertTestUser(t, db, "test-password")
	targetTokens := make([]string, 2)
	for i := range targetTokens {
		token, err := store.Create(ctx, target, time.Now().Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		targetTokens[i] = token
	}
	otherToken, err := store.Create(ctx, other, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	if err := store.DeleteAllForUser(ctx, target); err != nil {
		t.Fatal(err)
	}

	for _, token := range targetTokens {
		if userID, err := store.Get(ctx, token); err != nil || userID != "" {
			t.Fatalf("target session survived: user=%q err=%v", userID, err)
		}
	}
	if userID, err := store.Get(ctx, otherToken); err != nil || userID != other {
		t.Fatalf("other user's session: user=%q err=%v", userID, err)
	}
}

func TestUserRepositoryUpdates(t *testing.T) {
	db := openTestDB(t)
	ctx := t.Context()
	repo := mysql.NewUserRepository(db)
	id, email := insertTestUser(t, db, "old-password-for-test")

	updated, err := repo.UpdateDisplayName(ctx, id, "新しい表示名")
	if err != nil || updated.DisplayName != "新しい表示名" || updated.ID != id {
		t.Fatalf("UpdateDisplayName() = %+v, %v", updated, err)
	}
	if got, err := repo.GetByID(ctx, id); err != nil || got == nil || got.DisplayName != "新しい表示名" {
		t.Fatalf("GetByID() = %+v, %v", got, err)
	}

	if err := repo.UpdatePassword(ctx, id, "new-password-for-test"); err != nil {
		t.Fatal(err)
	}
	if u, err := repo.VerifyCredentials(ctx, user.Email(email), "new-password-for-test"); err != nil || u == nil {
		t.Fatalf("new password rejected: %v, %v", u, err)
	}
	if u, err := repo.VerifyCredentials(ctx, user.Email(email), "old-password-for-test"); err != nil || u != nil {
		t.Fatalf("old password still accepted: %v, %v", u, err)
	}

	missing := uuid.NewString()
	if _, err := repo.UpdateDisplayName(ctx, missing, "x"); !errors.Is(err, repository.ErrUserNotFound) {
		t.Fatalf("UpdateDisplayName(missing) = %v", err)
	}
	if err := repo.UpdatePassword(ctx, missing, "new-password-for-test"); !errors.Is(err, repository.ErrUserNotFound) {
		t.Fatalf("UpdatePassword(missing) = %v", err)
	}
}
