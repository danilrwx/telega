package telega

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestQuitCommandIsRunInPlaceOfQuitting(t *testing.T) {
	t.Setenv("TUI_QUIT_COMMAND", "")

	if putAway() {
		t.Fatal("put away with no command to do it")
	}

	mark := filepath.Join(t.TempDir(), "ran")
	t.Setenv("TUI_QUIT_COMMAND", "touch '"+mark+"'")

	if !putAway() {
		t.Fatal("the command was not taken")
	}

	for range 100 {
		if _, err := os.Stat(mark); err == nil {
			return
		}

		time.Sleep(20 * time.Millisecond)
	}

	t.Fatal("the command did not run")
}

func TestCtrlCOnceIsAStepBackAndTwiceQuits(t *testing.T) {
	t.Setenv("TUI_QUIT_COMMAND", "")

	a := app{ready: true}
	requests := make(chan request, 4)

	if !a.input(key{name: "quit"}, requests) || a.status != "Ctrl+C again to quit" {
		t.Fatalf("one Ctrl+C quit, or said nothing: %q", a.status)
	}

	// Another key in between, and it is one Ctrl+C again.
	a.input(key{name: "down"}, requests)

	if !a.input(key{name: "quit"}, requests) {
		t.Fatal("two Ctrl+C with a key between them quit")
	}

	if a.input(key{name: "quit"}, requests) {
		t.Fatal("two Ctrl+C in a row did not quit")
	}

	// Too late is once again.
	a.quitAsked = time.Now().Add(-3 * time.Second)

	if !a.input(key{name: "quit"}, requests) {
		t.Fatal("a Ctrl+C long after the first quit")
	}
}

func TestReactionsAreTextOnlyOnATextConsole(t *testing.T) {
	for _, c := range []struct {
		mode, term, outer string
		text              bool
	}{
		// Over SSH and under tmux: no COLORTERM, and still a terminal with emoji.
		{"", "xterm-256color", "", false},
		{"", "tmux-256color", "xterm-256color", false},
		{"", "tmux-256color", "", false},
		// A console, seen directly or through tmux.
		{"", "linux", "", true},
		{"", "wsvt25", "", true},
		{"", "tmux-256color", "vt220", true},
		// Asked for by name.
		{"emoji", "linux", "", false},
		{"text", "xterm-kitty", "", true},
	} {
		if got := textReactions(c.mode, c.term, c.outer); got != c.text {
			t.Errorf("%+v: %v", c, got)
		}
	}
}
