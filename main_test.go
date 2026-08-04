package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"zalman-alpha2-ds-display-driver/pkg/display"
)

// fakeDisplay implements display.Display for testing run()'s disconnect
// handling: the keepalive goroutine fails immediately, which run() must
// surface instead of waiting for the next render tick.
type fakeDisplay struct {
	keepAliveErr error
	overlayCalls int
	streaming    bool
}

func (f *fakeDisplay) Handshake() error              { return nil }
func (f *fakeDisplay) Close() error                  { return nil }
func (f *fakeDisplay) SetBackground([]byte) error    { return nil }
func (f *fakeDisplay) SetTheme(*display.Theme) error { return nil }
func (f *fakeDisplay) StartStream() error            { return nil }
func (f *fakeDisplay) StreamFrame([]byte) error      { return nil }
func (f *fakeDisplay) StopStream() error             { return nil }
func (f *fakeDisplay) SetOverlay([]byte) error {
	f.overlayCalls++
	if f.overlayCalls > 1 {
		return errors.New("no device")
	}
	return nil
}
func (f *fakeDisplay) UpdateOverlay([]byte) error       { return nil }
func (f *fakeDisplay) ClearOverlay() error              { return nil }
func (f *fakeDisplay) SetBrightness(uint8) error        { return nil }
func (f *fakeDisplay) SetRotation(display.Rotate) error { return nil }

func (f *fakeDisplay) StartKeepAlive(_ time.Duration) (stop func(), done <-chan error) {
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan error, 1)
	go func() {
		select {
		case <-ctx.Done():
			ch <- nil
		case <-time.After(10 * time.Millisecond):
			ch <- f.keepAliveErr
		}
	}()
	return cancel, ch
}

func TestRunSurfacesKeepAliveError(t *testing.T) {
	f := &fakeDisplay{keepAliveErr: errors.New("device gone")}

	start := time.Now()
	err := run(context.Background(), f, time.Hour, nil, nil, nil, nil)
	if err == nil {
		t.Fatal("run returned nil, want keepalive error")
	}
	if !errors.Is(err, f.keepAliveErr) {
		t.Fatalf("got %v, want %v", err, f.keepAliveErr)
	}
	// run() must notice the keepalive failure without waiting a whole
	// (here, one-hour) render tick.
	if time.Since(start) > 2*time.Second {
		t.Fatalf("run took %v, expected to return promptly on keepalive error", time.Since(start))
	}
}

func TestRunSurfacesOverlayError(t *testing.T) {
	f := &fakeDisplay{keepAliveErr: nil}

	err := run(context.Background(), f, time.Millisecond, nil, nil, nil, nil)
	if err == nil || err.Error() != "no device" {
		t.Fatalf("got %v, want overlay error", err)
	}
}
