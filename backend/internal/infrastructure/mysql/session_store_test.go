package mysql_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"connectrpc.com/connect"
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
	first := rpc.NewAuthServer(mysql.NewUserRepository(db), mysql.NewSessionStore(db), time.Hour, nil)
	secondStore := mysql.NewSessionStore(db)
	second := rpc.NewAuthServer(mysql.NewUserRepository(db), secondStore, time.Hour, nil)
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
