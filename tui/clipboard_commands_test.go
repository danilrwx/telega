package tui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestClipboardToolsAreTriedWithoutADisplay(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")

	if commands := ClipboardCommands(t.Context(), "image/png"); len(commands) != 0 {
		t.Fatalf("tools that are not there: %v", commands)
	}

	for _, name := range []string{"xclip", "wl-paste"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	commands := ClipboardCommands(t.Context(), "image/png")
	if len(commands) != 2 || filepath.Base(commands[0].Path) != "wl-paste" || filepath.Base(commands[1].Path) != "xclip" {
		t.Fatalf("without a display: %v", commands)
	}

	if args := commands[1].Args; args[len(args)-2] != "image/png" || args[len(args)-1] != "-o" {
		t.Fatalf("xclip asked with %v", args)
	}

	// With a display, only its own tool, as before.
	t.Setenv("DISPLAY", ":0")

	if commands := ClipboardCommands(t.Context(), "text"); len(commands) != 1 || commands[0].Args[len(commands[0].Args)-2] != "UTF8_STRING" {
		t.Fatalf("with a display: %v", commands)
	}
}
