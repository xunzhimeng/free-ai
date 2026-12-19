//go:build unit

package service

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// stubMonitorSvc implements monitorRunnerSvc to isolate runner unit tests.
type stubMonitorSvc struct {
	enabled   []*ChannelMonitor
	listCount atomic.Int64
	runCount  atomic.Int64
}

func (s *stubMonitorSvc) ListEnabledMonitors(_ context.Context) ([]*ChannelMonitor, error) {
	s.listCount.Add(1)
	return s.enabled, nil
}

func (s *stubMonitorSvc) RunCheck(_ context.Context, _ int64) ([]*CheckResult, error) {
	s.runCount.Add(1)
	return nil, nil
}

func newRunnerForTest(svc monitorRunnerSvc) *ChannelMonitorRunner {
	return newChannelMonitorRunner(svc, nil)
}

func runnerTaskCount(r *ChannelMonitorRunner) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.tasks)
}

// TestStart_IsNoOpForRetiredV1Polling verifies Start never scans or schedules V1 monitors.
func TestStart_IsNoOpForRetiredV1Polling(t *testing.T) {
	svc := &stubMonitorSvc{
		enabled: []*ChannelMonitor{
			{ID: 1, Enabled: true, IntervalSeconds: 60},
			{ID: 2, Enabled: true, IntervalSeconds: 60},
			{ID: 3, Enabled: true, IntervalSeconds: 60, APIKeyDecryptFailed: true},
		},
	}
	r := newRunnerForTest(svc)
	r.Start()

	r.mu.Lock()
	started := r.started
	r.mu.Unlock()
	if started {
		t.Fatal("expected retired runner to remain not started")
	}
	if got := runnerTaskCount(r); got != 0 {
		t.Fatalf("expected 0 scheduled tasks after no-op Start, got %d", got)
	}
	if got := svc.listCount.Load(); got != 0 {
		t.Fatalf("expected ListEnabledMonitors not to be called, got %d calls", got)
	}
	if got := svc.runCount.Load(); got != 0 {
		t.Fatalf("expected RunCheck not to be called, got %d calls", got)
	}

	stoppedWithin(t, r, 2*time.Second)
}

// TestSchedule_AfterRetiredStartIsNoOp verifies Schedule adds no tasks while Start is a no-op.
func TestSchedule_AfterRetiredStartIsNoOp(t *testing.T) {
	svc := &stubMonitorSvc{}
	r := newRunnerForTest(svc)
	r.Start()

	r.Schedule(&ChannelMonitor{ID: 1, Name: "m1", Enabled: true, IntervalSeconds: 60})
	if got := runnerTaskCount(r); got != 0 {
		t.Fatalf("expected 0 scheduled tasks, got %d", got)
	}
	if got := svc.runCount.Load(); got != 0 {
		t.Fatalf("expected RunCheck not to be called, got %d calls", got)
	}

	r.Unschedule(1)
	stoppedWithin(t, r, 2*time.Second)
}

// TestStop_IdempotentAndPrompt verifies Start/Stop handle nil receivers and repeated Stop calls.
func TestStop_IdempotentAndPrompt(t *testing.T) {
	var nilRunner *ChannelMonitorRunner
	nilRunner.Start()
	nilRunner.Stop()

	svc := &stubMonitorSvc{}
	r := newRunnerForTest(svc)
	r.Start()
	stoppedWithin(t, r, 2*time.Second)
	stoppedWithin(t, r, 2*time.Second)
}

// TestInFlight_AcquireReleaseSymmetric verifies in-flight slot acquisition and release stay paired.
func TestInFlight_AcquireReleaseSymmetric(t *testing.T) {
	svc := &stubMonitorSvc{}
	r := newRunnerForTest(svc)

	if !r.tryAcquireInFlight(42) {
		t.Fatal("first acquire should succeed")
	}
	if r.tryAcquireInFlight(42) {
		t.Fatal("second acquire (no release) must fail")
	}
	r.releaseInFlight(42)
	if !r.tryAcquireInFlight(42) {
		t.Fatal("acquire after release should succeed")
	}
	r.releaseInFlight(42)
}

// stoppedWithin calls Stop concurrently and fails if it does not return within timeout.
func stoppedWithin(t *testing.T, r *ChannelMonitorRunner, timeout time.Duration) {
	t.Helper()
	done := make(chan struct{})
	var once sync.Once
	go func() {
		r.Stop()
		once.Do(func() { close(done) })
	}()
	select {
	case <-done:
	case <-time.After(timeout):
		t.Fatalf("Stop did not return within %s", timeout)
	}
}
