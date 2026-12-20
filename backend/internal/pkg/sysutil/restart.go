// Package sysutil provides system-level utilities for process management.
package sysutil

import (
	"log"
	"os"
	"runtime"
	"syscall"
	"time"
)

var (
	restartGOOS  = runtime.GOOS
	restartDelay = 100 * time.Millisecond
	sendRestart  = func() error {
		proc, err := os.FindProcess(os.Getpid())
		if err != nil {
			return err
		}
		return proc.Signal(syscall.SIGTERM)
	}
	exitFallback = os.Exit
)

func triggerGracefulRestart() {
	if err := sendRestart(); err != nil {
		log.Printf("Failed to send SIGTERM for graceful restart (%v); falling back to os.Exit(0)", err)
		exitFallback(0)
	}
}

// RestartService triggers a service restart by sending SIGTERM so the main
// server runs its graceful drain and cleanup hooks (including releasing
// process-owned Redis concurrency slots) before exiting for systemd/Docker.
//
// Prerequisites:
//   - Linux OS with systemd (Restart=always) or container supervisor restart policy
func RestartService() error {
	if restartGOOS != "linux" {
		log.Println("Service restart via exit only works on Linux with systemd")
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
