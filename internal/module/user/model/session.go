package model

import (
	"database/sql"
	"time"

	"github.com/51open-net/stocknest/pkg/db"
)

type Session struct {
	db.Model
	UserID    int64        `gorm:"type:bigint unsigned;not null;index:idx_user_id"`
	SessionID string       `gorm:"type:char(43);not null;uniqueIndex:uk_session_id"`
	ExpiresAt time.Time    `gorm:"type:datetime(3);not null;index:idx_expires_at"`
	RevokedAt sql.NullTime `gorm:"type:datetime(3);index:idx_revoked_at"`
}

func (Session) TableName() string { return "user_sessions" }

type SessionFilter struct {
	ID        db.F[int64]
	UserID    db.F[int64]
	SessionID db.F[string]
	ExpiresAt db.F[time.Time]
	RevokedAt db.F[sql.NullTime]
}
