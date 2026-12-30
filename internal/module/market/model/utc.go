package model

import (
	"context"
	"fmt"
	"reflect"
	"time"

	"gorm.io/gorm/schema"
)

// DATETIME does not carry a time zone. Market timestamps use UTC explicitly,
// while task timestamps use the process local time zone.
type utcDateTime struct{}

type taskDateTime struct{}

func init() {
	schema.RegisterSerializer("market_utc", utcDateTime{})
	schema.RegisterSerializer("task_local", taskDateTime{})
}

func (taskDateTime) Value(_ context.Context, _ *schema.Field, _ reflect.Value, value any) (any, error) {
	t := value.(time.Time)
	if t.IsZero() {
		return nil, nil
	}
	return t.In(time.Local).Format(time.DateTime + ".000"), nil
}

func (utcDateTime) Value(_ context.Context, _ *schema.Field, _ reflect.Value, value any) (any, error) {
	return value.(time.Time).UTC().Format(time.DateTime), nil
}

func (utcDateTime) Scan(ctx context.Context, field *schema.Field, dst reflect.Value, value any) error {
	return scanDateTime(ctx, field, dst, value, time.UTC)
}

func (taskDateTime) Scan(ctx context.Context, field *schema.Field, dst reflect.Value, value any) error {
	return scanDateTime(ctx, field, dst, value, time.Local)
}

func scanDateTime(ctx context.Context, field *schema.Field, dst reflect.Value, value any, location *time.Location) error {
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
	at, err := time.ParseInLocation(time.DateTime, text, location)
	if err != nil {
		return fmt.Errorf("parse %s: %w", field.DBName, err)
	}
	return field.Set(ctx, dst, at)
}
