// Package sysutil provides system-level utilities for process management.
package sysutil

import (
	"log"
	"os"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
)

var (
	restartGOOS            = runtime.GOOS
	restartDelay           = 100 * time.Millisecond
	restartRequests        = make(chan struct{}, 1)
	restartChannelObserved atomic.Bool
	sendRestart            = func() error {
		proc, err := os.FindProcess(os.Getpid())
		if err != nil {
			return err
		}
		return proc.Signal(syscall.SIGTERM)
	}
	exitFallback = os.Exit
)

// RestartRequests lets the process owner drain HTTP requests, billing workers,
// and process-owned Redis concurrency slots before returning from main.
// The supervisor (systemd/Docker) then restarts the exited process.
func RestartRequests() <-chan struct{} {
	restartChannelObserved.Store(true)
	return restartRequests
}

func triggerGracefulRestart() {
	if err := sendRestart(); err != nil {
		log.Printf("Failed to send SIGTERM for graceful restart (%v); falling back to os.Exit(0)", err)
		exitFallback(0)
	}
}

// RestartService triggers a graceful service restart on Linux so the main
// server drains active requests and runs cleanup hooks (including billing
// workers and process-owned Redis concurrency slots) before exiting for
// systemd/Docker to restart it.
//
// When the process owner is listening on RestartRequests(), repeated requests
// coalesce onto that channel without terminating the caller or sending a
// redundant signal. Otherwise it falls back to delayed SIGTERM (and os.Exit(0)
// if signaling fails).
func RestartService() error {
	if restartGOOS != "linux" {
		log.Println("Service restart via exit only works on Linux with systemd")
		return nil
	}

	if restartChannelObserved.Load() {
		select {
		case restartRequests <- struct{}{}:
			log.Println("Service restart requested, draining active requests")
		default:
		}
		return nil
	}

	log.Println("Initiating service restart by graceful shutdown signal (SIGTERM)...")
	log.Println("systemd will automatically restart the service (Restart=always)")

	// Give a moment for logs to flush and response to be sent
	go func() {
		time.Sleep(restartDelay)
		triggerGracefulRestart()
	}()

	return nil
}

// RestartServiceAsync is a fire-and-forget version of RestartService.
// It logs errors instead of returning them, suitable for goroutine usage.
func RestartServiceAsync() {
	if err := RestartService(); err != nil {
		log.Printf("Service restart failed: %v", err)
		log.Println("Please restart the service manually: sudo systemctl restart sub2api")
	}
}
