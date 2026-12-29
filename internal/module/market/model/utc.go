package model

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"gorm.io/gorm/schema"
)

// MySQL's loc=Local would convert a time.Time to the host time zone on write.
// Bind UTC clock text instead and interpret DATETIME fields in UTC on read.
type utcDateTime struct{}

type taskDateTime struct{ utcDateTime }

func init() {
	schema.RegisterSerializer("market_utc", utcDateTime{})
	schema.RegisterSerializer("task_utc", taskDateTime{})
}

func (taskDateTime) Value(_ context.Context, _ *schema.Field, _ reflect.Value, value any) (any, error) {
	t := value.(time.Time)
	if t.IsZero() {
		return nil, nil
	}
	return TaskDateTime(t), nil
}

func (utcDateTime) Value(_ context.Context, _ *schema.Field, _ reflect.Value, value any) (any, error) {
	return value.(time.Time).UTC().Format(time.DateTime), nil
}

func (utcDateTime) Scan(ctx context.Context, field *schema.Field, dst reflect.Value, value any) error {
	var text string
	switch v := value.(type) {
	case nil:
		return field.Set(ctx, dst, time.Time{})
	case time.Time:
		text = v.Format(time.DateTime + ".999999999")
	case []byte:
		text = string(v)
	case string:
		text = v
	default:
		return fmt.Errorf("unexpected %s type %T", field.DBName, value)
	}
	at, err := time.Parse(time.DateTime, text)
	if err != nil {
		return fmt.Errorf("parse %s: %w", field.DBName, err)
	}
	return field.Set(ctx, dst, at)
}
