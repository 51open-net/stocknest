package model

import (
	"time"

	"github.com/51open-net/stocknest/pkg/db"
)

// Task times are UTC DATETIME(3). Missing times are stored as NULL.
type TaskRun struct {
	ID                                    int64  `gorm:"primaryKey"`
	Instance                              string `gorm:"size:96;index:idx_instance"`
	Task                                  string `gorm:"size:24;index:idx_task_schedule,priority:1"`
	TriggerType                           string `gorm:"size:16"`
	UserID                                int64
	Scheduled                             time.Time `gorm:"type:datetime(3);serializer:task_utc;index:idx_task_schedule,priority:2"`
	Started                               time.Time `gorm:"type:datetime(3);serializer:task_utc;index:idx_started"`
	Finished                              time.Time `gorm:"type:datetime(3);serializer:task_utc"`
	Status                                string    `gorm:"size:24;index:idx_run_status"`
	Total, Succeeded, Failed, Empty, Rows int
	Message                               string `gorm:"size:512"`
}

func (TaskRun) TableName() string { return "market_task_runs" }

type TaskRunFilter struct {
	Task, Status db.F[string]
	Started      db.F[string]
}

type TaskItem struct {
	ID                int64     `gorm:"primaryKey"`
	RunID             int64     `gorm:"index:idx_run_symbol,priority:1"`
	Symbol            string    `gorm:"size:16;index:idx_run_symbol,priority:2;index:idx_symbol_task,priority:1"`
	Task              string    `gorm:"size:24;index:idx_symbol_task,priority:2"`
	Attempt           time.Time `gorm:"type:datetime(3);serializer:task_utc;index:idx_attempt;index:idx_symbol_task,priority:3"`
	Source, Status    string    `gorm:"size:24"`
	First, Last       time.Time `gorm:"type:datetime(3);serializer:task_utc"`
	Duration          int64     // elapsed milliseconds
	Rows              int
	Message, Fallback string `gorm:"size:512"`
}

func (TaskItem) TableName() string { return "market_task_items" }

type TaskItemFilter struct{ RunID db.F[int64] }

// TaskState represents one process lifetime, shared by its two workers.
type TaskState struct {
	ID        int64  `gorm:"primaryKey"`
	Instance  string `gorm:"size:96;not null;uniqueIndex:uk_instance"`
	Enabled   bool
	Boot      time.Time `gorm:"type:datetime(3);serializer:task_utc"`
	Heartbeat time.Time `gorm:"type:datetime(3);serializer:task_utc;index:idx_heartbeat"`
	Stopped   bool
	LastError time.Time `gorm:"type:datetime(3);serializer:task_utc"`
}

func (TaskState) TableName() string { return "market_task_states" }

type TaskStateFilter struct{ Heartbeat db.F[string] }

// TaskDateTime formats query parameters with the same precision as stored values.
func TaskDateTime(t time.Time) string {
	return t.UTC().Format(time.DateTime + ".000")
}

// TaskMillis preserves the monitor API's zero value for missing times.
func TaskMillis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}
