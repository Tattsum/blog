package rpc_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"connectrpc.com/connect"

	"github.com/Tattsum/blog/backend/internal/domain/repository"
	"github.com/Tattsum/blog/backend/internal/domain/user"
	rpcpkg "github.com/Tattsum/blog/backend/internal/interface/rpc"
	blogv1 "github.com/Tattsum/blog/gen/blog/v1"
	"github.com/Tattsum/blog/gen/blog/v1/blogv1connect"
)

type unavailableKeysError struct{}

func (unavailableKeysError) Error() string     { return "signing keys unavailable" }
func (unavailableKeysError) Unavailable() bool { return true }

type accessVerifierFunc func(http.Header) error

func (f accessVerifierFunc) Verify(_ context.Context, header http.Header) error { return f(header) }

type recordingUserRepository struct {
	credentialChecks int
}

func (r *recordingUserRepository) GetByID(context.Context, string) (*user.User, error) {
	return nil, nil
}

func (r *recordingUserRepository) GetByEmail(context.Context, user.Email) (*user.User, error) {
	return nil, nil
}

func (r *recordingUserRepository) VerifyCredentials(context.Context, user.Email, string) (*repository.VerifiedCredentials, error) {
	r.credentialChecks++
	return &repository.VerifiedCredentials{UserID: "admin"}, nil
}

type recordingSessionStore struct {
	created int
}

func (s *recordingSessionStore) Create(context.Context, repository.VerifiedCredentials, time.Time) (string, error) {
	s.created++
	return "session-token", nil
}

func (s *recordingSessionStore) Get(context.Context, string) (string, error) { return "", nil }

func (s *recordingSessionStore) Delete(context.Context, string) error { return nil }

func (s *recordingSessionStore) ChangePassword(context.Context, repository.VerifiedCredentials, string, string, time.Time) (string, error) {
	return "", errors.New("not used")
}

func TestAuthServerLoginRequiresCloudflareAccess(t *testing.T) {
	const accessHeader = "Cf-Access-Jwt-Assertion"
	acceptValidAssertion := accessVerifierFunc(func(h http.Header) error {
		if h.Get(accessHeader) != "valid" {
			return errors.New("invalid assertion")
		}
		return nil
	})
	tests := []struct {
		name          string
		access        rpcpkg.AccessVerifier
		assertion     string
		wantCode      connect.Code
		wantSession   bool
		wantPasswords int
	}{
		{name: "verification disabled keeps password login", access: nil, wantSession: true, wantPasswords: 1},
		{name: "verified Access user can log in", access: acceptValidAssertion, assertion: "valid", wantSession: true, wantPasswords: 1},
		{name: "missing Access token is refused before the password check", access: acceptValidAssertion, wantCode: connect.CodePermissionDenied},
		{name: "invalid Access token is refused before the password check", access: acceptValidAssertion, assertion: "forged", wantCode: connect.CodePermissionDenied},
		{
			name:      "unreachable Access signing keys are reported as unavailable, not as a missing sign-in",
			access:    accessVerifierFunc(func(http.Header) error { return fmt.Errorf("verify: %w", unavailableKeysError{}) }),
			assertion: "valid",
			wantCode:  connect.CodeUnavailable,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := &recordingUserRepository{}
			sessions := &recordingSessionStore{}
			srv := rpcpkg.NewAuthServer(users, sessions, time.Hour, tt.access, nil)
			req := connect.NewRequest(&blogv1.LoginRequest{Email: "admin@example.com", Password: "password"})
			if tt.assertion != "" {
				req.Header().Set(accessHeader, tt.assertion)
			}

			res, err := srv.Login(t.Context(), req)

			if tt.wantSession {
				if err != nil || res.Msg.SessionToken == "" {
					t.Fatalf("Login() = %v, %v; want a session", res, err)
				}
			} else if connect.CodeOf(err) != tt.wantCode {
				t.Fatalf("Login() error code = %v (%v), want %v", connect.CodeOf(err), err, tt.wantCode)
			}
			if users.credentialChecks != tt.wantPasswords {
				t.Fatalf("password checks = %d, want %d", users.credentialChecks, tt.wantPasswords)
			}
			wantCreated := 0
			if tt.wantSession {
				wantCreated = 1
			}
			if sessions.created != wantCreated {
				t.Fatalf("sessions created = %d, want %d", sessions.created, wantCreated)
			}
		})
	}
}

func TestLoginDuringAccessVerificationReturnsRequestCancellation(t *testing.T) {
	tests := []struct {
		name       string
		newContext func(context.Context) (context.Context, context.CancelFunc)
		wantCode   connect.Code
	}{
		{name: "caller canceled", newContext: context.WithCancel, wantCode: connect.CodeCanceled},
		{
			name: "request deadline expired",
			newContext: func(ctx context.Context) (context.Context, context.CancelFunc) {
				return context.WithDeadline(ctx, time.Now().Add(-time.Second))
			},
			wantCode: connect.CodeDeadlineExceeded,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := connect.NewUnaryHandler(blogv1connect.AuthServiceLoginProcedure, func(ctx context.Context, req *connect.Request[blogv1.LoginRequest]) (*connect.Response[blogv1.LoginResponse], error) {
				ctx, cancel := tt.newContext(ctx)
				defer cancel()
				access := accessVerifierFunc(func(http.Header) error {
					cancel()
					return ctx.Err()
				})
				auth := rpcpkg.NewAuthServer(&recordingUserRepository{}, &recordingSessionStore{}, time.Hour, access, nil)
				return auth.Login(ctx, req)
			})
			server := httptest.NewServer(handler)
			t.Cleanup(server.Close)
			client := blogv1connect.NewAuthServiceClient(server.Client(), server.URL)

			_, err := client.Login(t.Context(), connect.NewRequest(&blogv1.LoginRequest{}))
			if code := connect.CodeOf(err); code != tt.wantCode {
				t.Fatalf("Login() error code = %v (%v), want %v", code, err, tt.wantCode)
			}
		})
	}
}

func (r *recordingUserRepository) UpdateDisplayName(context.Context, string, string) (*user.User, error) {
	return nil, nil
}
