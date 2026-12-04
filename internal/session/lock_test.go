package session

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// The second one is another process: a lock of this kind belongs to the open
// file, and one process may take it twice.
func TestOnlyOneTelegaUsesASession(t *testing.T) {
	if dir := os.Getenv("TELEGA_LOCK_TEST"); dir != "" {
		if err := lock(dir); err != nil {
			_, _ = os.Stdout.WriteString(err.Error())
		}

		return
	}

	dir := t.TempDir()

	second := func() string {
		cmd := exec.Command(os.Args[0], "-test.run=TestOnlyOneTelegaUsesASession")

		cmd.Env = append(os.Environ(), "TELEGA_LOCK_TEST="+dir)

		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}

		return string(out)
	}

	if said := second(); strings.Contains(said, "already running") {
		t.Fatalf("a session nobody uses was refused: %s", said)
	}

	if err := lock(dir); err != nil {
		t.Fatal(err)
	}

	defer func() {
		_ = held.Close()
		held = nil
	}()

	if said := second(); !strings.Contains(said, "already running") {
		t.Fatalf("a second Telega was let in: %q", said)
	}
}
