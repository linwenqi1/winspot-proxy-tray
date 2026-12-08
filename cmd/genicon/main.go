package main

import (
	"fmt"
	"os"
	"path/filepath"

	"winspot-proxy-tray/internal/tray"
)

// Small utility to export the programmatic multi-size icon.ico into build/windows/icon.ico
// for embedding into the Windows executable via rsrc (.syso).
func main() {
	out := filepath.Join("build", "windows", "icon.ico")
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if err := os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "mkdir failed: %v\n", err)
		os.Exit(1)
	}
	if err := os.WriteFile(out, tray.AppIconICO(), 0o644); err != nil {
		fmt.Fprintf(os.Stderr, "write icon failed: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("generated %s\n", out)
}
