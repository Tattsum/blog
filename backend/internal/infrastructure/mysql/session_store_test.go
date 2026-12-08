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
	credentials := verifyTestCredentials(t, mysql.NewUserRepository(db), email, "test-password")
	expired, err := secondStore.Create(ctx, credentials, time.Now().Add(-time.Minute))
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

func verifyTestCredentials(t *testing.T, repo *mysql.UserRepository, email, password string) repository.VerifiedCredentials {
	t.Helper()
	verified, err := repo.VerifyCredentials(t.Context(), user.Email(email), password)
	if err != nil || verified == nil {
		t.Fatalf("VerifyCredentials returned no credentials: %v", err)
	}
	return *verified
}

func TestPasswordChangeRotatesOnlyTheUsersSessionsAndRejectsStaleCredentials(t *testing.T) {
	db := openTestDB(t)
	ctx := t.Context()
	store := mysql.NewSessionStore(db)
	repo := mysql.NewUserRepository(db)
	target, email := insertTestUser(t, db, "test-password")
	other, otherEmail := insertTestUser(t, db, "test-password")
	credentials := verifyTestCredentials(t, repo, email, "test-password")
	otherCredentials := verifyTestCredentials(t, repo, otherEmail, "test-password")
	expiresAt := time.Now().Add(time.Hour)
	targetTokens := make([]string, 2)
	for i := range targetTokens {
		token, err := store.Create(ctx, credentials, expiresAt)
		if err != nil {
			t.Fatal(err)
		}
		targetTokens[i] = token
	}
	otherToken, err := store.Create(ctx, otherCredentials, expiresAt)
	if err != nil {
		t.Fatal(err)
	}

	newToken, err := store.ChangePassword(ctx, credentials, targetTokens[0], "new-password-for-test", expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, credentials, expiresAt); !errors.Is(err, repository.ErrAuthenticationExpired) {
		t.Fatalf("session creation with credentials verified before the change: %v", err)
	}
	if _, err := store.ChangePassword(ctx, credentials, targetTokens[1], "second-password-for-test", expiresAt); !errors.Is(err, repository.ErrAuthenticationExpired) {
		t.Fatalf("password change with stale credentials: %v", err)
	}
	if userID, err := store.Get(ctx, newToken); err != nil || userID != target {
		t.Fatalf("new session: user=%q err=%v", userID, err)
	}
	verifyTestCredentials(t, repo, email, "new-password-for-test")
	if verified, err := repo.VerifyCredentials(ctx, user.Email(email), "test-password"); err != nil || verified != nil {
		t.Fatalf("old password accepted or lookup failed: %v", err)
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

func TestPasswordChangeRollsBackIfTheReplacementSessionCannotBeIssued(t *testing.T) {
	db := openTestDB(t)
	db.SetMaxOpenConns(1)
	ctx := t.Context()
	if _, err := db.ExecContext(ctx, "SET SESSION sql_mode = 'STRICT_ALL_TABLES'"); err != nil {
		t.Fatal(err)
	}
	store := mysql.NewSessionStore(db)
	repo := mysql.NewUserRepository(db)
	id, email := insertTestUser(t, db, "test-password")
	credentials := verifyTestCredentials(t, repo, email, "test-password")
	token, err := store.Create(ctx, credentials, time.Now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}

	outsideDATETIMERange := time.Date(10000, time.January, 1, 0, 0, 0, 0, time.UTC)
	if _, err := store.ChangePassword(ctx, credentials, token, "new-password-for-test", outsideDATETIMERange); err == nil {
		t.Fatal("password change succeeded despite invalid replacement session expiry")
	}

	verifyTestCredentials(t, repo, email, "test-password")
	if userID, err := store.Get(ctx, token); err != nil || userID != id {
		t.Fatalf("original session: user=%q err=%v", userID, err)
	}
}

func TestPasswordChangeRollsBackWhenTheCurrentSessionWasRevoked(t *testing.T) {
	db := openTestDB(t)
	ctx := t.Context()
	store := mysql.NewSessionStore(db)
	repo := mysql.NewUserRepository(db)
	id, email := insertTestUser(t, db, "test-password")
	credentials := verifyTestCredentials(t, repo, email, "test-password")
	expiresAt := time.Now().Add(time.Hour)
	current, err := store.Create(ctx, credentials, expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	other, err := store.Create(ctx, credentials, expiresAt)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, current); err != nil {
		t.Fatal(err)
	}

	if _, err := store.ChangePassword(ctx, credentials, current, "new-password-for-test", expiresAt); !errors.Is(err, repository.ErrAuthenticationExpired) {
		t.Fatalf("change after logout: %v", err)
	}

	verifyTestCredentials(t, repo, email, "test-password")
	if userID, err := store.Get(ctx, other); err != nil || userID != id {
		t.Fatalf("other session: user=%q err=%v", userID, err)
	}
}

func TestUserRepositoryUpdates(t *testing.T) {
	db := openTestDB(t)
	ctx := t.Context()
	repo := mysql.NewUserRepository(db)
	id, _ := insertTestUser(t, db, "old-password-for-test")

	updated, err := repo.UpdateDisplayName(ctx, id, "新しい表示名")
	if err != nil || updated.DisplayName != "新しい表示名" || updated.ID != id {
		t.Fatalf("UpdateDisplayName() = %+v, %v", updated, err)
	}
	if got, err := repo.GetByID(ctx, id); err != nil || got == nil || got.DisplayName != "新しい表示名" {
		t.Fatalf("GetByID() = %+v, %v", got, err)
	}

	missing := uuid.NewString()
	if _, err := repo.UpdateDisplayName(ctx, missing, "x"); !errors.Is(err, repository.ErrUserNotFound) {
		t.Fatalf("UpdateDisplayName(missing) = %v", err)
	}
}
