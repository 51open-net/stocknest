package service

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"log/slog"
	"strings"
	"time"

	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/config"
	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/user"
	"github.com/51open-net/stocknest/internal/module/user/dao"
	"github.com/51open-net/stocknest/internal/module/user/model"
	"github.com/51open-net/stocknest/pkg/db"
	"github.com/samber/do/v2"
)

type Service struct {
	users      user.UserDAO
	sessions   user.SessionDAO
	sessionTTL time.Duration
	logger     *slog.Logger
}

// baseLogger returns the service logger, or the default logger when the
// service was built without one.
func (s *Service) baseLogger() *slog.Logger {
	if s.logger == nil {
		return slog.Default()
	}
	return s.logger
}

// log returns the service logger with the attributes of the current request,
// so that a service record links to the request that caused it.
func (s *Service) log(ctx context.Context) *slog.Logger {
	return s.baseLogger().With(logging.ContextAttrs(ctx)...)
}

var _ user.Service = (*Service)(nil)

func New(i do.Injector) (user.Service, error) {
	cfg, err := do.Invoke[config.Config](i)
	if err != nil {
		return nil, err
	}

	dbConn, err := do.Invoke[*gorm.DB](i)
	if err != nil {
		return nil, err
	}
	logger, logErr := do.Invoke[*slog.Logger](i)
	if logErr != nil {
		logger = slog.Default()
	}

	return &Service{
		users:      dao.NewUserDao(dbConn),
		sessions:   dao.NewSessionDao(dbConn),
		sessionTTL: cfg.Auth.SessionTTL,
		logger:     logger.With("module", "user"),
	}, nil
}

func (s *Service) Login(ctx context.Context, username, password string) (user.Session, error) {
	if err := ctx.Err(); err != nil {
		return user.Session{}, err
	}
	stored, err := s.users.FindOne(ctx, &model.UserFilter{Username: db.Eq(username), Status: db.Eq("enabled")})
	if err != nil && !db.IsRecordNotFound(err) {
		logging.Record(ctx, s.log(ctx), "load account failed", err, "stage", "login")
		return user.Session{}, user.ErrInvalidCredentials
	}
	if stored == nil || stored.Status != "enabled" || bcrypt.CompareHashAndPassword(stored.PasswordHash, []byte(password)) != nil {
		return user.Session{}, user.ErrInvalidCredentials
	}
	token, err := newSessionToken()
	if err != nil {
		return user.Session{}, logging.Error(ctx, s.log(ctx), "create session token failed", err, "stage", "login")
	}
	expiresAt := time.Now().Add(s.sessionTTL)
	if err := s.sessions.Create(ctx, &model.Session{UserID: stored.ID, SessionID: token, ExpiresAt: expiresAt}); err != nil {
		return user.Session{}, logging.Error(ctx, s.log(ctx), "store session failed", err, "stage", "login", "user_id", stored.ID)
	}
	return user.Session{ID: token, User: stored, ExpiresAt: expiresAt}, nil
}

func (s *Service) Current(ctx context.Context, sessionID string) (user.Session, error) {
	if err := ctx.Err(); err != nil {
		return user.Session{}, err
	}
	stored, err := s.sessions.FindOne(ctx, &model.SessionFilter{
		SessionID: db.Eq(sessionID),
		ExpiresAt: db.Gt(time.Now()),
		RevokedAt: db.EqOrNull(sql.NullTime{}),
	})
	if err != nil && !db.IsRecordNotFound(err) {
		logging.Record(ctx, s.log(ctx), "load session failed", err, "stage", "current")
		return user.Session{}, user.ErrInvalidSession
	}
	if stored == nil {
		return user.Session{}, user.ErrInvalidSession
	}
	account, err := s.users.FindOneByID(ctx, stored.UserID)
	if err != nil && !db.IsRecordNotFound(err) {
		logging.Record(ctx, s.log(ctx), "load account failed", err, "stage", "current", "user_id", stored.UserID)
		return user.Session{}, user.ErrInvalidSession
	}
	if account == nil || account.Status != "enabled" {
		return user.Session{}, user.ErrInvalidSession
	}
	return user.Session{ID: stored.SessionID, User: account, ExpiresAt: stored.ExpiresAt}, nil
}

func (s *Service) Logout(ctx context.Context, sessionID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(sessionID) == "" {
		return nil
	}
	_, err := s.sessions.Update(ctx, &model.SessionFilter{SessionID: db.Eq(sessionID)}, map[string]any{"revoked_at": sql.NullTime{Time: time.Now(), Valid: true}})
	if err != nil {
		return logging.Error(ctx, s.log(ctx), "revoke session failed", err, "stage", "logout")
	}
	return nil
}

func newSessionToken() (string, error) {
	var bytes [32]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(bytes[:]), nil
}
