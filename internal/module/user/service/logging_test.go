package service

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/51open-net/stocknest/internal/logging"
	"github.com/51open-net/stocknest/internal/module/user"
	"github.com/51open-net/stocknest/internal/module/user/model"
	"github.com/51open-net/stocknest/pkg/db"
)

// failingSessionDAO fails every read and write with the same error.
type failingSessionDAO struct{ err error }

func (d *failingSessionDAO) Create(context.Context, *model.Session, ...db.Option) error {
	return d.err
}

func (d *failingSessionDAO) FindOne(context.Context, *model.SessionFilter, ...db.Option) (*model.Session, error) {
	return nil, d.err
}

func (d *failingSessionDAO) Update(context.Context, *model.SessionFilter, map[string]any) (int64, error) {
	return 0, d.err
}

func TestLoginRecordsSessionFailures(t *testing.T) {
	account, err := NewAccount("alice", []byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	users := &fakeUserDAO{}
	if err := users.Create(t.Context(), account); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	service := &Service{
		users:      users,
		sessions:   &failingSessionDAO{err: errors.New("database is down")},
		sessionTTL: time.Hour,
		logger:     slog.New(slog.NewJSONHandler(&buf, nil)),
	}
	_, err = service.Login(t.Context(), "alice", "secret")
	if err == nil {
		t.Fatal("Login() error = nil, want the database failure")
	}
	if !logging.IsLogged(err) {
		t.Fatal("IsLogged() = false, want the failure to be recorded")
	}
	record := buf.String()
	for _, want := range []string{"store session failed", "database is down"} {
		if !strings.Contains(record, want) {
			t.Fatalf("log record %q misses %q", record, want)
		}
	}
}

func TestLogoutRecordsRevokeFailures(t *testing.T) {
	var buf bytes.Buffer
	service := &Service{
		users:      &fakeUserDAO{},
		sessions:   &failingSessionDAO{err: errors.New("database is down")},
		sessionTTL: time.Hour,
		logger:     slog.New(slog.NewJSONHandler(&buf, nil)),
	}
	err := service.Logout(t.Context(), "session")
	if err == nil {
		t.Fatal("Logout() error = nil, want the database failure")
	}
	if !logging.IsLogged(err) {
		t.Fatal("IsLogged() = false, want the failure to be recorded")
	}
	if !strings.Contains(buf.String(), "revoke session failed") {
		t.Fatalf("log record = %q", buf.String())
	}
}

func TestUnknownAccountStaysUnrecorded(t *testing.T) {
	var buf bytes.Buffer
	service := &Service{
		users:      &fakeUserDAO{},
		sessions:   &fakeSessionDAO{},
		sessionTTL: time.Hour,
		logger:     slog.New(slog.NewJSONHandler(&buf, nil)),
	}
	_, err := service.Login(t.Context(), "nobody", "secret")
	if !errors.Is(err, user.ErrInvalidCredentials) {
		t.Fatalf("Login() error = %v, want %v", err, user.ErrInvalidCredentials)
	}
	if buf.Len() != 0 {
		t.Fatalf("log record = %q, want no record for an unknown account", buf.String())
	}
}
