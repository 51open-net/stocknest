package dao

import (
	"github.com/samber/do/v2"
	"gorm.io/gorm"

	"github.com/51open-net/stocknest/internal/module/user/model"
	"github.com/51open-net/stocknest/pkg/db"
)

func Init(i do.Injector) (err error) {
	dbConn, err := do.Invoke[*gorm.DB](i)
	if err != nil {
		return
	}

	if err = Migrate(dbConn); err != nil {
		return
	}

	do.ProvideValue(i, NewUserDao(dbConn))
	do.ProvideValue(i, NewSessionDao(dbConn))
	return nil
}

// Migrate prepares the account and session tables.
func Migrate(dbConn *gorm.DB) error {
	if err := RenameIndexes(dbConn); err != nil {
		return err
	}
	return dbConn.AutoMigrate(&model.User{}, &model.Session{})
}

// RenameIndexes upgrades account and session index names without altering columns.
func RenameIndexes(conn *gorm.DB) error {
	for _, idx := range []struct{ table, old, name string }{
		{"user_users", "uk_auth_users_username", "uk_username"},
		{"user_users", "idx_auth_users_status", "idx_status"},
		{"user_sessions", "idx_auth_sessions_user", "idx_user_id"},
		{"user_sessions", "uk_auth_sessions_session_id", "uk_session_id"},
		{"user_sessions", "idx_auth_sessions_expires", "idx_expires_at"},
		{"user_sessions", "idx_auth_sessions_revoked", "idx_revoked_at"},
	} {
		if err := db.RenameIndex(conn, idx.table, idx.old, idx.name); err != nil {
			return err
		}
	}
	return nil
}
