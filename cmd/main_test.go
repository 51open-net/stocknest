package main

import (
	"testing"
	"time"
)

func TestSetServiceTimeZone(t *testing.T) {
	previous := time.Local
	t.Cleanup(func() { time.Local = previous })

	if err := setServiceTimeZone(); err != nil {
		t.Fatal(err)
	}
	if time.Local.String() != serviceTimeZone {
		t.Fatalf("time.Local = %q, want %q", time.Local, serviceTimeZone)
	}
	if _, offset := time.Now().In(time.Local).Zone(); offset != 8*60*60 {
		t.Fatalf("time.Local offset = %d, want %d", offset, 8*60*60)
	}
}
