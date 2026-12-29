package model

import "github.com/51open-net/stocknest/pkg/db"

// Task timestamps use Unix milliseconds, including zero for missing values.
type TaskRun struct {
	ID                                    int64  `gorm:"primaryKey"`
	Instance                              string `gorm:"size:96;index:idx_instance"`
	Task                                  string `gorm:"size:24;index:idx_task_schedule,priority:1"`
	TriggerType                           string `gorm:"size:16"`
	UserID                                int64
	Scheduled                             int64 `gorm:"index:idx_task_schedule,priority:2"`
	Started                               int64 `gorm:"index:idx_started"`
	Finished                              int64
	Status                                string `gorm:"size:24;index:idx_run_status"`
	Total, Succeeded, Failed, Empty, Rows int
	Message                               string `gorm:"size:512"`
}

func (TaskRun) TableName() string { return "market_task_runs" }

type TaskRunFilter struct {
	Task, Status db.F[string]
	Started      db.F[int64]
}

type TaskItem struct {
	ID                    int64  `gorm:"primaryKey"`
	RunID                 int64  `gorm:"index:idx_run_symbol,priority:1"`
	Symbol                string `gorm:"size:16;index:idx_run_symbol,priority:2;index:idx_symbol_task,priority:1"`
	Task                  string `gorm:"size:24;index:idx_symbol_task,priority:2"`
	Attempt               int64  `gorm:"index:idx_attempt;index:idx_symbol_task,priority:3"`
	Source, Status        string `gorm:"size:24"`
	First, Last, Duration int64
	Rows                  int
	Message, Fallback     string `gorm:"size:512"`
}

func (TaskItem) TableName() string { return "market_task_items" }

type TaskItemFilter struct{ RunID db.F[int64] }

// TaskState represents one process lifetime, shared by its two workers.
type TaskState struct {
	Instance  string `gorm:"size:96;primaryKey"`
	Enabled   bool
	Boot      int64
	Heartbeat int64 `gorm:"index:idx_heartbeat"`
	Stopped   bool
	LastError int64
}

func (TaskState) TableName() string { return "market_task_states" }

type TaskStateFilter struct{ Heartbeat db.F[int64] }
