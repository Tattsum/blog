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

	errDisplayNameLength      = errors.New("表示名は1文字以上100文字以内で入力してください。")
	errMissingPasswords       = errors.New("現在のパスワードと新しいパスワードを入力してください。")
	errNewPasswordTooShort    = errors.New("新しいパスワードは15文字以上にしてください。")
	errNewPasswordTooLong     = errors.New("新しいパスワードは72バイト以内にしてください。全角文字は1文字あたり3バイトです。")
	errWrongCurrentPassword   = errors.New("現在のパスワードが正しくありません。")
	errPasswordBreached       = errors.New("このパスワードは過去に漏えいしたことが確認されています。別のパスワードを指定してください。")
	errBreachCheckUnavailable = errors.New("漏えいパスワードの照合ができないため、パスワードを変更できません。しばらくしてからやり直してください。")
)

const defaultSessionDur = 24 * time.Hour

type AccessVerifier interface {
	Verify(ctx context.Context, header http.Header) error
}

type PasswordBreachChecker interface {
	IsPwned(ctx context.Context, password string) (bool, error)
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
	breachChecker   PasswordBreachChecker
}

func NewAuthServer(userRepo repository.UserRepository, sessionStore SessionStore, sessionDuration time.Duration, loginAccess AccessVerifier, breachChecker PasswordBreachChecker) *AuthServer {
	if sessionDuration <= 0 {
		sessionDuration = defaultSessionDur
	}
	return &AuthServer{
		userRepo:        userRepo,
		sessionStore:    sessionStore,
		sessionDuration: sessionDuration,
		loginAccess:     loginAccess,
		breachChecker:   breachChecker,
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

func (s *AuthServer) UpdateProfile(ctx context.Context, req *connect.Request[blogv1.UpdateProfileRequest]) (*connect.Response[blogv1.UpdateProfileResponse], error) {
	userID, err := s.sessionUserID(ctx, req.Header())
	if err != nil {
		return nil, err
	}
	displayName, err := user.NormalizeDisplayName(req.Msg.GetDisplayName())
	if err != nil {
		slog.WarnContext(ctx, "profile change rejected", "user_id", userID, "reason", "invalid_display_name")
		return nil, connect.NewError(connect.CodeInvalidArgument, errDisplayNameLength)
	}
	u, err := s.userRepo.UpdateDisplayName(ctx, userID, displayName)
	if errors.Is(err, repository.ErrUserNotFound) {
		return nil, connect.NewError(connect.CodeUnauthenticated, errInvalidOrExpiredSession)
	}
	if err != nil {
		return nil, MapHandlerError(err)
	}
	slog.InfoContext(ctx, "profile changed", "user_id", userID)
	return connect.NewResponse(&blogv1.UpdateProfileResponse{
		Id:          u.ID,
		Email:       u.Email.String(),
		DisplayName: u.DisplayName,
	}), nil
}

func (s *AuthServer) ChangePassword(ctx context.Context, req *connect.Request[blogv1.ChangePasswordRequest]) (*connect.Response[blogv1.ChangePasswordResponse], error) {
	if err := s.requireAccess(ctx, req.Header(), "password change rejected without Cloudflare Access"); err != nil {
		return nil, err
	}
	userID, err := s.sessionUserID(ctx, req.Header())
	if err != nil {
		return nil, err
	}
	currentPassword := req.Msg.GetCurrentPassword()
	newPassword := req.Msg.GetNewPassword()
	if currentPassword == "" || newPassword == "" {
		return nil, passwordChangeRejected(ctx, userID, "missing_input", errMissingPasswords)
	}
	switch err := user.ValidateNewPassword(newPassword); {
	case errors.Is(err, user.ErrPasswordTooShort):
		return nil, passwordChangeRejected(ctx, userID, "too_short", errNewPasswordTooShort)
	case errors.Is(err, user.ErrPasswordTooLong):
		return nil, passwordChangeRejected(ctx, userID, "too_long", errNewPasswordTooLong)
	case err != nil:
		return nil, MapHandlerError(err)
	}
	u, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, MapHandlerError(err)
	}
	if u == nil {
		return nil, connect.NewError(connect.CodeUnauthenticated, errInvalidOrExpiredSession)
	}
	verified, err := s.userRepo.VerifyCredentials(ctx, u.Email, currentPassword)
	if err != nil {
		return nil, MapHandlerError(err)
	}
	if verified == nil {
		return nil, passwordChangeRejected(ctx, userID, "wrong_current_password", errWrongCurrentPassword)
	}
	breached, err := s.breachChecker.IsPwned(ctx, newPassword)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		if unavailable, ok := errors.AsType[unavailableError](err); ok && unavailable.Unavailable() {
			slog.ErrorContext(ctx, "password change stopped: breach check unavailable", "user_id", userID, "err", err)
			return nil, connect.NewError(connect.CodeUnavailable, errBreachCheckUnavailable)
		}
		return nil, MapHandlerError(err)
	}
	if breached {
		return nil, passwordChangeRejected(ctx, userID, "breached_password", errPasswordBreached)
	}
	// ハッシュ更新を先にすると、途中で失敗したとき旧セッションが新パスワードの後も生き残る。
	if err := s.sessionStore.DeleteAllForUser(ctx, userID); err != nil {
		return nil, MapHandlerError(err)
	}
	if err := s.userRepo.UpdatePassword(ctx, userID, newPassword); err != nil {
		if errors.Is(err, repository.ErrUserNotFound) {
			return nil, connect.NewError(connect.CodeUnauthenticated, errInvalidOrExpiredSession)
		}
		return nil, MapHandlerError(err)
	}
	expiresAt := time.Now().Add(s.sessionDuration)
	token, err := s.sessionStore.Create(ctx, userID, expiresAt)
	if err != nil {
		return nil, MapHandlerError(err)
	}
	slog.InfoContext(ctx, "password changed", "user_id", userID, "result", "success")
	return connect.NewResponse(&blogv1.ChangePasswordResponse{
		SessionToken: token,
		ExpiresAt:    expiresAt.Format(time.RFC3339),
	}), nil
}

func passwordChangeRejected(ctx context.Context, userID, reason string, cause error) error {
	slog.WarnContext(ctx, "password change rejected", "user_id", userID, "result", "rejected", "reason", reason)
	return connect.NewError(connect.CodeInvalidArgument, cause)
}
