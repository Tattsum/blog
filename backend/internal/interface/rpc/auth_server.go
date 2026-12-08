package rpc

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"connectrpc.com/connect"
	"github.com/Tattsum/blog/backend/internal/domain/repository"
	"github.com/Tattsum/blog/backend/internal/domain/user"
	blogv1 "github.com/Tattsum/blog/gen/blog/v1"
	"github.com/Tattsum/blog/gen/blog/v1/blogv1connect"
)

var (
	errMissingCredentials      = errors.New("email and password are required")
	errInvalidCredentials      = errors.New("invalid email or password")
	errMissingSession          = errors.New("missing or invalid Authorization header")
	errInvalidOrExpiredSession = errors.New("session invalid or expired")
	errAccessRequired          = errors.New("sign in through Cloudflare Access before logging in")
	errAccessUnavailable       = errors.New("cannot verify Cloudflare Access right now")
)

const defaultSessionDur = 24 * time.Hour

type AccessVerifier interface {
	Verify(ctx context.Context, header http.Header) error
}

type unavailableError interface {
	error
	Unavailable() bool
}

type AuthServer struct {
	blogv1connect.UnimplementedAuthServiceHandler
	userRepo        repository.UserRepository
	sessionStore    SessionStore
	sessionDuration time.Duration
	loginAccess     AccessVerifier
}

func NewAuthServer(userRepo repository.UserRepository, sessionStore SessionStore, sessionDuration time.Duration, loginAccess AccessVerifier) *AuthServer {
	if sessionDuration <= 0 {
		sessionDuration = defaultSessionDur
	}
	return &AuthServer{
		userRepo:        userRepo,
		sessionStore:    sessionStore,
		sessionDuration: sessionDuration,
		loginAccess:     loginAccess,
	}
}

func (s *AuthServer) requireAccess(ctx context.Context, header http.Header, rejectedLog string) error {
	if s.loginAccess == nil {
		return nil
	}
	err := s.loginAccess.Verify(ctx, header)
	if err == nil {
		return nil
	}
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	if unavailable, ok := errors.AsType[unavailableError](err); ok && unavailable.Unavailable() {
		slog.ErrorContext(ctx, "cloudflare access keys unavailable", "err", err)
		return connect.NewError(connect.CodeUnavailable, errAccessUnavailable)
	}
	slog.WarnContext(ctx, rejectedLog, "err", err)
	return connect.NewError(connect.CodePermissionDenied, errAccessRequired)
}

func (s *AuthServer) sessionUserID(ctx context.Context, header http.Header) (string, error) {
	token := bearerToken(header)
	if token == "" {
		return "", connect.NewError(connect.CodeUnauthenticated, errMissingSession)
	}
	userID, err := s.sessionStore.Get(ctx, token)
	if err != nil {
		return "", MapHandlerError(err)
	}
	if userID == "" {
		return "", connect.NewError(connect.CodeUnauthenticated, errInvalidOrExpiredSession)
	}
	return userID, nil
}

func (s *AuthServer) Login(ctx context.Context, req *connect.Request[blogv1.LoginRequest]) (*connect.Response[blogv1.LoginResponse], error) {
	if err := s.requireAccess(ctx, req.Header(), "login rejected without Cloudflare Access"); err != nil {
		return nil, err
	}
	email := strings.TrimSpace(req.Msg.GetEmail())
	password := req.Msg.GetPassword()
	if email == "" || password == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, errMissingCredentials)
	}
	u, err := s.userRepo.VerifyCredentials(ctx, user.Email(email), password)
	if err != nil {
		return nil, MapHandlerError(err)
	}
	if u == nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, errInvalidCredentials)
	}
	expiresAt := time.Now().Add(s.sessionDuration)
	token, err := s.sessionStore.Create(ctx, u.ID, expiresAt)
	if err != nil {
		return nil, MapHandlerError(err)
	}
	return connect.NewResponse(&blogv1.LoginResponse{
		SessionToken: token,
		ExpiresAt:    expiresAt.Format(time.RFC3339),
	}), nil
}

func (s *AuthServer) Logout(ctx context.Context, req *connect.Request[blogv1.LogoutRequest]) (*connect.Response[blogv1.LogoutResponse], error) {
	token := bearerToken(req.Header())
	if token != "" {
		if err := s.sessionStore.Delete(ctx, token); err != nil {
			return nil, MapHandlerError(err)
		}
	}
	return connect.NewResponse(&blogv1.LogoutResponse{}), nil
}

func (s *AuthServer) GetMe(ctx context.Context, req *connect.Request[blogv1.GetMeRequest]) (*connect.Response[blogv1.GetMeResponse], error) {
	userID, err := s.sessionUserID(ctx, req.Header())
	if err != nil {
		return nil, err
	}
	u, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, MapHandlerError(err)
	}
	if u == nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, errInvalidOrExpiredSession)
	}
	return connect.NewResponse(&blogv1.GetMeResponse{
		Id:          u.ID,
		Email:       u.Email.String(),
		DisplayName: u.DisplayName,
	}), nil
}
