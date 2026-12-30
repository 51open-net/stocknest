package model

import (
	"context"
	"reflect"
	"testing"
	"time"

	"gorm.io/gorm/schema"
)

func TestTaskDateTimeUsesLocalTime(t *testing.T) {
	previous := time.Local
	t.Cleanup(func() { time.Local = previous })
	time.Local = time.FixedZone("Asia/Shanghai", 8*60*60)

	at := time.Date(2026, time.January, 2, 3, 4, 5, 678000000, time.UTC)
	if got, want := TaskDateTime(at), "2026-01-02 11:04:05.678"; got != want {
		t.Fatalf("TaskDateTime() = %q, want %q", got, want)
	}
	value, err := (taskDateTime{}).Value(context.Background(), nil, reflect.Value{}, at)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := value, "2026-01-02 11:04:05.678"; got != want {
		t.Fatalf("serialized value = %q, want %q", got, want)
	}
}

func TestTaskDateTimeScansInLocalTime(t *testing.T) {
	previous := time.Local
	t.Cleanup(func() { time.Local = previous })
	time.Local = time.FixedZone("Asia/Shanghai", 8*60*60)

	var got time.Time
	field := &schema.Field{Set: func(_ context.Context, dst reflect.Value, value any) error {
		dst.Set(reflect.ValueOf(value))
		return nil
	}}
	err := (taskDateTime{}).Scan(context.Background(), field, reflect.ValueOf(&got).Elem(), []byte("2026-01-02 11:04:05.678"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Location() != time.Local {
		t.Fatalf("location = %v, want %v", got.Location(), time.Local)
	}
	if got.Hour() != 11 || got.Nanosecond() != 678000000 {
		t.Fatalf("scanned time = %v, want local 11:04:05.678", got)
	}
}
