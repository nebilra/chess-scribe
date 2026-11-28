package tui

import (
	"bytes"
	"os"
	"testing"
	"time"
)

func TestOpenSessionRequiresInputAndOutput(t *testing.T) {
	if _, err := OpenSession(nil, &bytes.Buffer{}); err == nil {
		t.Fatal("OpenSession accepted a nil input")
	}

	input, err := os.CreateTemp(t.TempDir(), "session")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = input.Close() }()

	if _, err := OpenSession(input, nil); err == nil {
		t.Fatal("OpenSession accepted a nil output")
	}
}

func TestSettleTimerLifecycle(t *testing.T) {
	timer := NewSettleTimer(time.Hour)
	if timer.C() != nil {
		t.Fatal("new timer is already running")
	}

	timer.Reset()
	if timer.C() == nil {
		t.Fatal("C is nil after Reset")
	}

	timer.Stop()
	if timer.C() != nil {
		t.Fatal("C is not nil after Stop")
	}

	timer.Stop()
}
