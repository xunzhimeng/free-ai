package sysutil

import (
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestRestartService_SendsSIGTERMOnLinux(t *testing.T) {
	origGOOS, origDelay, origSend, origExit := restartGOOS, restartDelay, sendRestart, exitFallback
	t.Cleanup(func() {
		restartGOOS, restartDelay, sendRestart, exitFallback = origGOOS, origDelay, origSend, origExit
	})

	done := make(chan struct{}, 1)
	var exited atomic.Bool
	restartGOOS = "linux"
	restartDelay = 5 * time.Millisecond
	sendRestart = func() error {
		done <- struct{}{}
		return nil
	}
	exitFallback = func(int) {
		exited.Store(true)
	}

	if err := RestartService(); err != nil {
		t.Fatalf("RestartService() error = %v", err)
	}
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for SIGTERM restart hook")
	}
	if exited.Load() {
		t.Fatal("must not call os.Exit fallback when SIGTERM succeeds")
	}
}

func TestRestartService_FallsBackToExitWhenSignalFails(t *testing.T) {
	origGOOS, origDelay, origSend, origExit := restartGOOS, restartDelay, sendRestart, exitFallback
	t.Cleanup(func() {
		restartGOOS, restartDelay, sendRestart, exitFallback = origGOOS, origDelay, origSend, origExit
	})

	exitCode := make(chan int, 1)
	restartGOOS = "linux"
	restartDelay = 5 * time.Millisecond
	sendRestart = func() error {
		return errors.New("signal failed")
	}
	exitFallback = func(code int) {
		exitCode <- code
	}

	if err := RestartService(); err != nil {
		t.Fatalf("RestartService() error = %v", err)
	}
	select {
	case code := <-exitCode:
		if code != 0 {
			t.Fatalf("fallback exit code = %d, want 0", code)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for os.Exit fallback")
	}
}

func TestRestartService_NoOpOutsideLinux(t *testing.T) {
	origGOOS, origDelay, origSend, origExit := restartGOOS, restartDelay, sendRestart, exitFallback
	t.Cleanup(func() {
		restartGOOS, restartDelay, sendRestart, exitFallback = origGOOS, origDelay, origSend, origExit
	})

	var called atomic.Bool
	restartGOOS = "darwin"
	restartDelay = 5 * time.Millisecond
	sendRestart = func() error {
		called.Store(true)
		return nil
	}
	exitFallback = func(int) {
		called.Store(true)
	}

	if err := RestartService(); err != nil {
		t.Fatalf("RestartService() error = %v", err)
	}
	time.Sleep(25 * time.Millisecond)
	if called.Load() {
		t.Fatal("must not trigger restart outside linux")
	}
}

func TestRestartService_SignalsRestartRequestsChannelWhenObserved(t *testing.T) {
	origGOOS, origDelay, origSend, origExit := restartGOOS, restartDelay, sendRestart, exitFallback
	origObserved := restartChannelObserved.Load()
	drain := func() {
		for {
			select {
			case <-restartRequests:
			default:
				return
			}
		}
	}
	drain()
	t.Cleanup(func() {
		drain()
		restartChannelObserved.Store(origObserved)
		restartGOOS, restartDelay, sendRestart, exitFallback = origGOOS, origDelay, origSend, origExit
	})

	var fallbackCalled atomic.Bool
	restartGOOS = "linux"
	restartDelay = 5 * time.Millisecond
	sendRestart = func() error {
		fallbackCalled.Store(true)
		return nil
	}
	exitFallback = func(int) {
		fallbackCalled.Store(true)
	}

	ch := RestartRequests()
	if err := RestartService(); err != nil {
		t.Fatalf("RestartService() error = %v", err)
	}
	// Second call must coalesce without blocking.
	if err := RestartService(); err != nil {
		t.Fatalf("second RestartService() error = %v", err)
	}
	select {
	case <-ch:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for RestartRequests channel signal")
	}
	time.Sleep(25 * time.Millisecond)
	if fallbackCalled.Load() {
		t.Fatal("must not invoke SIGTERM/exit fallback when RestartRequests is observed")
	}
}
