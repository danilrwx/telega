package tui

import "testing"

func TestTmuxTellsWhatTheTerminalCanDraw(t *testing.T) {
	for output, want := range map[string]graphicsModes{
		// Kitty by the name TERM gave, or, over SSH with a plain TERM, by what
		// the terminal answered tmux.
		"xterm-kitty|on||bpaste,RGB|1|kitty(0.42.1)":          {kitty: true},
		"xterm-256color|on||bpaste,RGB|1|kitty(0.51.1)":       {kitty: true},
		"xterm-256color|all||bpaste,RGB|0|kitty(0.51.1)":      {kitty: true},
		"xterm-256color|off||bpaste,RGB|1|kitty(0.51.1)":      {},
		"xterm-256color|on||bpaste,RGB|1|":                    {},
		"xterm-256color|on||bpaste,RGB|1|iTerm2 3.5.0":        {},
		"foot|on|1|bpaste,sixel|1|foot(1.20.2)":               {sixel: true, sixelPassthrough: true},
		"xterm-256color|on|1|bpaste,sixel|1|foot(1.20.2)":     {sixel: true, sixelPassthrough: true},
		"xterm-256color|on||bpaste|1|a|terminal|with|bars(1)": {},
		// Nobody is attached: tmux has nothing to say.
		"|on|||1|": {},
		"":         {},
	} {
		if got := parseTmuxGraphics(output); got != want {
			t.Errorf("%q: %+v, want %+v", output, got, want)
		}
	}
}
