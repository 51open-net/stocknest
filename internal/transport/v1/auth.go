package v1

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/user"
	authv1 "github.com/51open-net/stocknest/pkg/gen/auth/v1"
	authv1connect "github.com/51open-net/stocknest/pkg/gen/auth/v1/authv1connect"
)

const sessionCookieName = "stocknest_session"

type AuthService struct {
	userService user.Service
	logger      *slog.Logger
}

func NewAuthService(userService user.Service, logger *slog.Logger) *AuthService {
	return &AuthService{userService: userService, logger: logger}
}

func (s *AuthService) Login(ctx context.Context, request *authv1.LoginRequest) (*authv1.LoginResponse, error) {
	session, err := s.userService.Login(ctx, request.GetUsername(), request.GetPassword())
	if errors.Is(err, user.ErrInvalidCredentials) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "invalid username or password")
	}
	if err != nil {
		logFailure(ctx, s.logger, err, "Login")
		return nil, connect.NewError(connect.CodeInternal, "login failed")
	}
	setSessionCookie(ctx, session)
	return &authv1.LoginResponse{User: &authv1.User{Username: sessionUsername(session)}}, nil
}

func (s *AuthService) CurrentSession(ctx context.Context, _ *authv1.CurrentSessionRequest) (*authv1.CurrentSessionResponse, error) {
	session, err := s.userService.Current(ctx, requestCookie(ctx))
	if errors.Is(err, user.ErrInvalidSession) {
		return nil, connect.NewError(connect.CodeUnauthenticated, "not authenticated")
	}
	if err != nil {
		logFailure(ctx, s.logger, err, "CurrentSession")
		return nil, connect.NewError(connect.CodeInternal, "session lookup failed")
	}
	return &authv1.CurrentSessionResponse{User: &authv1.User{Username: sessionUsername(session)}}, nil
}

func (s *AuthService) Logout(ctx context.Context, _ *authv1.LogoutRequest) (*authv1.LogoutResponse, error) {
	if err := s.userService.Logout(ctx, requestCookie(ctx)); err != nil {
		logFailure(ctx, s.logger, err, "Logout")
		return nil, connect.NewError(connect.CodeInternal, "logout failed")
	}
	clearSessionCookie(ctx)
	return &authv1.LogoutResponse{}, nil
}

func setSessionCookie(ctx context.Context, session user.Session) {
	if info, ok := connect.CallInfoForServerContext(ctx); ok {
		info.ResponseHeader().Set("Cache-Control", "no-store")
		info.ResponseHeader().Add("Set-Cookie", (&http.Cookie{
			Name:     sessionCookieName,
			Value:    session.ID,
			Path:     "/",
			Expires:  session.ExpiresAt,
			MaxAge:   cookieMaxAge(session.ExpiresAt),
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		}).String())
	}
}

func clearSessionCookie(ctx context.Context) {
	if info, ok := connect.CallInfoForServerContext(ctx); ok {
		info.ResponseHeader().Set("Cache-Control", "no-store")
		info.ResponseHeader().Add("Set-Cookie", (&http.Cookie{
			Name:     sessionCookieName,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			SameSite: http.SameSiteLaxMode,
		}).String())
	}
}

func currentUserID(ctx context.Context, users user.Service) (int64, error) {
	cookie := requestCookie(ctx)
	if cookie == "" {
		return 0, connect.NewError(connect.CodeUnauthenticated, "请先登录")
	}
	session, err := users.Current(ctx, cookie)
	if err != nil {
		return 0, connect.NewError(connect.CodeUnauthenticated, "登录已失效，请重新登录")
	}
	id := sessionUserID(session)
	if info := logging.Info(ctx); info != nil {
		info.SetUserID(id)
	}
	return id, nil
}

// sessionUserID returns the account ID carried by a session.
func sessionUserID(session user.Session) int64 {
	if session.User == nil {
		return 0
	}
	return session.User.ID
}

// sessionUsername returns the account name carried by a session.
func sessionUsername(session user.Session) string {
	if session.User == nil {
		return ""
	}
	return session.User.Username
}

func requestCookie(ctx context.Context) string {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return ""
	}
	request := &http.Request{Header: http.Header{"Cookie": info.RequestHeader().Values("Cookie")}}
	cookie, err := request.Cookie(sessionCookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}

func cookieMaxAge(expiresAt time.Time) int {
	seconds := int(time.Until(expiresAt).Seconds())
	if seconds < 1 {
		return 1
	}
	return seconds
}

var _ authv1connect.AuthServiceHandler = (*AuthService)(nil)
