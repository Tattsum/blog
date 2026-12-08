package rpc_test

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/Tattsum/blog/backend/internal/domain/repository"
	"github.com/Tattsum/blog/backend/internal/domain/user"
	rpcpkg "github.com/Tattsum/blog/backend/internal/interface/rpc"
	blogv1 "github.com/Tattsum/blog/gen/blog/v1"
)

const (
	accountUserID   = "user-1"
	accountEmail    = "me@example.com"
	currentPassword = "current-password-123"
	newPassword     = "brand-new-password-456"
	validAssertion  = "valid"
)

type accountFixture struct {
	calls []string

	storedPassword string
	displayName    string
	savedName      string
	activeToken    string
	sessionErr     error
	deleteAllErr   error
	updateErr      error
	createErr      error
	pwned          bool
	pwnedErr       error
	onPwnedCheck   func()

	pwnedArg     string
	verifyEmail  user.Email
	verifyArg    string
	userIDByCall map[string]string
}

func (f *accountFixture) record(call string) { f.calls = append(f.calls, call) }

func (f *accountFixture) recordForUser(call, userID string) {
	f.record(call)
	f.userIDByCall[call] = userID
}

func (f *accountFixture) GetByID(context.Context, string) (*user.User, error) {
	return &user.User{ID: accountUserID, Email: accountEmail, DisplayName: f.displayName}, nil
}

func (f *accountFixture) GetByEmail(context.Context, user.Email) (*user.User, error) { return nil, nil }

func (f *accountFixture) VerifyCredentials(_ context.Context, email user.Email, plain string) (*user.User, error) {
	f.record("verify")
	f.verifyEmail, f.verifyArg = email, plain
	if plain != f.storedPassword {
		return nil, nil
	}
	return &user.User{ID: accountUserID, Email: accountEmail}, nil
}

func (f *accountFixture) UpdateDisplayName(_ context.Context, _ string, name string) (*user.User, error) {
	f.record("update-name")
	f.savedName = name
	return &user.User{ID: accountUserID, Email: accountEmail, DisplayName: name}, nil
}

func (f *accountFixture) UpdatePassword(_ context.Context, userID string, plain string) error {
	f.recordForUser("update-password", userID)
	if f.updateErr != nil {
		return f.updateErr
	}
	f.storedPassword = plain
	return nil
}

func (f *accountFixture) Create(_ context.Context, userID string, _ time.Time) (string, error) {
	f.recordForUser("create-session", userID)
	if f.createErr != nil {
		return "", f.createErr
	}
	return "new-session-token", nil
}

func (f *accountFixture) Get(_ context.Context, token string) (string, error) {
	if f.sessionErr != nil {
		return "", f.sessionErr
	}
	if token != f.activeToken {
		return "", nil
	}
	return accountUserID, nil
}

func (f *accountFixture) Delete(context.Context, string) error { return nil }

func (f *accountFixture) DeleteAllForUser(_ context.Context, userID string) error {
	f.recordForUser("delete-sessions", userID)
	return f.deleteAllErr
}

func (f *accountFixture) IsPwned(_ context.Context, password string) (bool, error) {
	f.record("pwned-check")
	f.pwnedArg = password
	if f.onPwnedCheck != nil {
		f.onPwnedCheck()
	}
	return f.pwned, f.pwnedErr
}

func newAccountFixture() *accountFixture {
	return &accountFixture{storedPassword: currentPassword, displayName: "Old Name", activeToken: "session-token", userIDByCall: map[string]string{}}
}

func requireAssertion(header http.Header) error {
	if header.Get("Cf-Access-Jwt-Assertion") != validAssertion {
		return errors.New("invalid assertion")
	}
	return nil
}

func TestChangePassword(t *testing.T) {
	tests := []struct {
		name         string
		access       bool
		assertion    string
		token        string
		current      string
		next         string
		setup        func(*accountFixture)
		wantCode     connect.Code
		wantCalls    []string
		wantPassword string
	}{
		{
			name: "missing Access is refused before any lookup", access: true, token: "session-token",
			current: currentPassword, next: newPassword,
			wantCode: connect.CodePermissionDenied, wantPassword: currentPassword,
		},
		{
			name: "no session is unauthenticated", access: true, assertion: validAssertion,
			current: currentPassword, next: newPassword,
			wantCode: connect.CodeUnauthenticated, wantPassword: currentPassword,
		},
		{
			name: "unknown session token is unauthenticated", access: true, assertion: validAssertion, token: "stale",
			current: currentPassword, next: newPassword,
			wantCode: connect.CodeUnauthenticated, wantPassword: currentPassword,
		},
		{
			name: "empty current password", access: true, assertion: validAssertion, token: "session-token",
			current: "", next: newPassword,
			wantCode: connect.CodeInvalidArgument, wantPassword: currentPassword,
		},
		{
			name: "empty new password", access: true, assertion: validAssertion, token: "session-token",
			current: currentPassword, next: "",
			wantCode: connect.CodeInvalidArgument, wantPassword: currentPassword,
		},
		{
			name: "14 characters is too short", access: true, assertion: validAssertion, token: "session-token",
			current: currentPassword, next: strings.Repeat("a", 14),
			wantCode: connect.CodeInvalidArgument, wantPassword: currentPassword,
		},
		{
			name: "73 bytes is too long", access: true, assertion: validAssertion, token: "session-token",
			current: currentPassword, next: strings.Repeat("あ", 25),
			wantCode: connect.CodeInvalidArgument, wantPassword: currentPassword,
		},
		{
			name: "wrong current password", access: true, assertion: validAssertion, token: "session-token",
			current: "not-the-password", next: newPassword,
			wantCode: connect.CodeInvalidArgument, wantCalls: []string{"verify"}, wantPassword: currentPassword,
		},
		{
			name: "breached password", access: true, assertion: validAssertion, token: "session-token",
			current: currentPassword, next: newPassword,
			setup:    func(f *accountFixture) { f.pwned = true },
			wantCode: connect.CodeInvalidArgument, wantCalls: []string{"verify", "pwned-check"}, wantPassword: currentPassword,
		},
		{
			name: "breach check unavailable stops the change", access: true, assertion: validAssertion, token: "session-token",
			current: currentPassword, next: newPassword,
			setup:    func(f *accountFixture) { f.pwnedErr = unavailableKeysError{} },
			wantCode: connect.CodeUnavailable, wantCalls: []string{"verify", "pwned-check"}, wantPassword: currentPassword,
		},
		{
			name: "session deletion failure leaves the password unchanged", access: true, assertion: validAssertion, token: "session-token",
			current: currentPassword, next: newPassword,
			setup:    func(f *accountFixture) { f.deleteAllErr = errors.New("db down") },
			wantCode: connect.CodeInternal, wantCalls: []string{"verify", "pwned-check", "delete-sessions"}, wantPassword: currentPassword,
		},
		{
			name: "session lookup failure calls nothing", access: true, assertion: validAssertion, token: "session-token",
			current: currentPassword, next: newPassword,
			setup:    func(f *accountFixture) { f.sessionErr = errors.New("db down") },
			wantCode: connect.CodeInternal, wantPassword: currentPassword,
		},
		{
			name: "password update failure issues no session and keeps the old password", access: true, assertion: validAssertion, token: "session-token",
			current: currentPassword, next: newPassword,
			setup:    func(f *accountFixture) { f.updateErr = errors.New("db down") },
			wantCode: connect.CodeInternal, wantCalls: []string{"verify", "pwned-check", "delete-sessions", "update-password"}, wantPassword: currentPassword,
		},
		{
			name: "user deleted before the update is unauthenticated", access: true, assertion: validAssertion, token: "session-token",
			current: currentPassword, next: newPassword,
			setup:    func(f *accountFixture) { f.updateErr = repository.ErrUserNotFound },
			wantCode: connect.CodeUnauthenticated, wantCalls: []string{"verify", "pwned-check", "delete-sessions", "update-password"}, wantPassword: currentPassword,
		},
		{
			name: "session issue failure leaves the new password in place", access: true, assertion: validAssertion, token: "session-token",
			current: currentPassword, next: newPassword,
			setup:    func(f *accountFixture) { f.createErr = errors.New("db down") },
			wantCode: connect.CodeInternal, wantCalls: []string{"verify", "pwned-check", "delete-sessions", "update-password", "create-session"}, wantPassword: newPassword,
		},
		{
			name: "success deletes sessions, then updates the password, then issues a session", access: true, assertion: validAssertion, token: "session-token",
			current: currentPassword, next: newPassword,
			wantCalls:    []string{"verify", "pwned-check", "delete-sessions", "update-password", "create-session"},
			wantPassword: newPassword,
		},
		{
			name: "without Access configured the check is skipped", token: "session-token",
			current: currentPassword, next: newPassword,
			wantCalls:    []string{"verify", "pwned-check", "delete-sessions", "update-password", "create-session"},
			wantPassword: newPassword,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAccountFixture()
			if tt.setup != nil {
				tt.setup(f)
			}
			var access rpcpkg.AccessVerifier
			if tt.access {
				access = accessVerifierFunc(requireAssertion)
			}
			srv := rpcpkg.NewAuthServer(f, f, time.Hour, access, f)
			req := connect.NewRequest(&blogv1.ChangePasswordRequest{CurrentPassword: tt.current, NewPassword: tt.next})
			if tt.assertion != "" {
				req.Header().Set("Cf-Access-Jwt-Assertion", tt.assertion)
			}
			if tt.token != "" {
				req.Header().Set("Authorization", "Bearer "+tt.token)
			}

			res, err := srv.ChangePassword(t.Context(), req)

			if gotCode := codeOrOK(err); gotCode != tt.wantCode {
				t.Fatalf("ChangePassword() code = %v (%v), want %v", gotCode, err, tt.wantCode)
			}
			if !slices.Equal(f.calls, tt.wantCalls) {
				t.Fatalf("calls = %v, want %v", f.calls, tt.wantCalls)
			}
			if f.storedPassword != tt.wantPassword {
				t.Fatalf("stored password = %q, want %q", f.storedPassword, tt.wantPassword)
			}
			if slices.Contains(f.calls, "verify") && (f.verifyEmail != accountEmail || f.verifyArg != tt.current) {
				t.Fatalf("VerifyCredentials(%q, %q), want the session user's email and the current password", f.verifyEmail, f.verifyArg)
			}
			if slices.Contains(f.calls, "pwned-check") && f.pwnedArg != tt.next {
				t.Fatalf("IsPwned(%q), want the new password", f.pwnedArg)
			}
			for call, userID := range f.userIDByCall {
				if userID != accountUserID {
					t.Fatalf("%s used user ID %q, want the session user %q", call, userID, accountUserID)
				}
			}
			if err != nil {
				return
			}
			if res.Msg.SessionToken != "new-session-token" {
				t.Fatalf("session token = %q", res.Msg.SessionToken)
			}
			if _, perr := time.Parse(time.RFC3339, res.Msg.ExpiresAt); perr != nil {
				t.Fatalf("expires_at %q is not RFC3339: %v", res.Msg.ExpiresAt, perr)
			}
		})
	}
}

func TestChangePasswordCanceledDuringBreachCheckReturnsRequestCancellation(t *testing.T) {
	f := newAccountFixture()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	f.onPwnedCheck = cancel
	f.pwnedErr = unavailableKeysError{}
	srv := rpcpkg.NewAuthServer(f, f, time.Hour, nil, f)
	req := connect.NewRequest(&blogv1.ChangePasswordRequest{CurrentPassword: currentPassword, NewPassword: newPassword})
	req.Header().Set("Authorization", "Bearer session-token")

	_, err := srv.ChangePassword(ctx, req)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("ChangePassword() error = %v, want context.Canceled", err)
	}
	if want := []string{"verify", "pwned-check"}; !slices.Equal(f.calls, want) {
		t.Fatalf("calls = %v, want %v", f.calls, want)
	}
}

func TestChangePasswordRejectionMessagesAreSafeToShow(t *testing.T) {
	forbidden := []string{`"`, "'", "`", "sql", "select", "insert", "update", "delete", "from ", "into ", "constraint"}
	cases := []struct {
		current, next string
		pwned         bool
	}{
		{current: "", next: ""},
		{current: currentPassword, next: "short"},
		{current: currentPassword, next: strings.Repeat("あ", 25)},
		{current: "wrong", next: newPassword},
		{current: currentPassword, next: newPassword, pwned: true},
	}
	for _, c := range cases {
		f := newAccountFixture()
		f.pwned = c.pwned
		srv := rpcpkg.NewAuthServer(f, f, time.Hour, nil, f)
		req := connect.NewRequest(&blogv1.ChangePasswordRequest{CurrentPassword: c.current, NewPassword: c.next})
		req.Header().Set("Authorization", "Bearer session-token")

		_, err := srv.ChangePassword(t.Context(), req)

		var cerr *connect.Error
		if !errors.As(err, &cerr) || cerr.Code() != connect.CodeInvalidArgument {
			t.Fatalf("err = %v, want InvalidArgument", err)
		}
		msg := strings.ToLower(cerr.Message())
		if len([]rune(msg)) > 200 {
			t.Fatalf("message too long: %q", msg)
		}
		for _, word := range forbidden {
			if strings.Contains(msg, word) {
				t.Fatalf("message %q contains %q", msg, word)
			}
		}
	}
}

func TestUpdateProfile(t *testing.T) {
	tests := []struct {
		name        string
		token       string
		adminKey    string
		displayName string
		wantCode    connect.Code
		wantSaved   string
	}{
		{name: "no session is unauthenticated", displayName: "New", wantCode: connect.CodeUnauthenticated},
		{name: "X-Admin-Key alone is unauthenticated", adminKey: "admin-secret", displayName: "New", wantCode: connect.CodeUnauthenticated},
		{name: "unknown session is unauthenticated", token: "stale", displayName: "New", wantCode: connect.CodeUnauthenticated},
		{name: "whitespace only is invalid", token: "session-token", displayName: "  \t ", wantCode: connect.CodeInvalidArgument},
		{name: "101 characters is invalid", token: "session-token", displayName: strings.Repeat("あ", 101), wantCode: connect.CodeInvalidArgument},
		{name: "saves the trimmed value and returns the stored one", token: "session-token", displayName: "  New Name  ", wantSaved: "New Name"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAccountFixture()
			srv := rpcpkg.NewAuthServer(f, f, time.Hour, nil, f)
			req := connect.NewRequest(&blogv1.UpdateProfileRequest{DisplayName: tt.displayName})
			if tt.token != "" {
				req.Header().Set("Authorization", "Bearer "+tt.token)
			}
			if tt.adminKey != "" {
				req.Header().Set("X-Admin-Key", tt.adminKey)
			}

			res, err := srv.UpdateProfile(t.Context(), req)

			if gotCode := codeOrOK(err); gotCode != tt.wantCode {
				t.Fatalf("UpdateProfile() code = %v (%v), want %v", gotCode, err, tt.wantCode)
			}
			if f.savedName != tt.wantSaved {
				t.Fatalf("saved name = %q, want %q", f.savedName, tt.wantSaved)
			}
			if err == nil && (res.Msg.DisplayName != tt.wantSaved || res.Msg.Email != accountEmail || res.Msg.Id != accountUserID) {
				t.Fatalf("response = %v", res.Msg)
			}
		})
	}
}

func codeOrOK(err error) connect.Code {
	if err == nil {
		return 0
	}
	return connect.CodeOf(err)
}
