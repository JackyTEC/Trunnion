//go:build !windows

// Non-Windows builds exist for testing: no window is opened and "Save As" writes
// straight into TrunnionData/exports.
package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
)

func fatal(msg string) { log.Fatal(msg) }

func openAppWindow(url string, done chan struct{}) error {
	fmt.Println("Trunnion is running at", url)
	return nil
}

func openWindow(url string) error { fmt.Println("Trunnion is already running at", url); return nil }

func saveDialog(name, dir string) (string, error) {
	d := filepath.Join(dataDir, "exports")
	if err := os.MkdirAll(d, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(d, name), nil
}
