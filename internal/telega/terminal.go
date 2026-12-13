package telega

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/danilrwx/telega/internal/session"
	"github.com/danilrwx/telega/tui"
	"github.com/danilrwx/telega/updater"
	"golang.org/x/term"
)

// Options configure the terminal client at startup.
type Options struct {
	Demo     bool
	QR       bool
	Version  string
	OpenLink string
}

type config struct {
	session.Account
	scratch, version string
	proxy            proxySettings
	proxySettingsErr error
}

const (
	enterScreen = "\x1b[?1049h\x1b[?2004h\x1b[?1004h"
	leaveScreen = "\x1b[?1004l\x1b[?2004l\x1b[0m\x1b[?25h\x1b[?1049l"
)

// Run starts the terminal client and waits for it to exit.
func Run(opts Options) error {
	demo := opts.Demo

	var (
		startupLink  *chatLinkTarget
		startupProxy string
	)

	if opts.OpenLink != "" {
		if demo {
			return errors.New("cannot open Telegram links in demo mode")
		}

		if _, matched, _ := parseProxyLink(opts.OpenLink); matched {
			startupProxy = opts.OpenLink
		} else if target, ok := parseChatLink(opts.OpenLink); ok {
			startupLink = &target
		} else {
			return errors.New("unsupported Telegram link")
		}
	}

	in, out := int(os.Stdin.Fd()), int(os.Stdout.Fd())
	if !term.IsTerminal(in) || !term.IsTerminal(out) {
		return errors.New("telega needs a terminal")
	}

	chatStatus := tui.OpenChatStatus()

	chatStatus.Clear()
	defer chatStatus.Clear()

	cfg := config{version: opts.Version}

	if !demo {
		var err error

		cfg.Account, err = session.Load()
		if err != nil {
			return err
		}

		cfg.scratch, err = os.MkdirTemp("", "telega-")
		if err != nil {
			return err
		}
		defer func() { _ = os.RemoveAll(cfg.scratch) }()
	}

	state, err := term.MakeRaw(in)
	if err != nil {
		return err
	}

	defer func() { _ = term.Restore(in, state) }()

	_, _ = io.WriteString(os.Stdout, enterScreen)
	defer func() { _, _ = io.WriteString(os.Stdout, leaveScreen) }()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer cancel()

	resize := make(chan os.Signal, 1)

	signal.Notify(resize, syscall.SIGWINCH)
	defer signal.Stop(resize)

	keys := make(chan key)

	keyDone := make(chan bool)
	go readKeys(ctx, in, os.Stdin, keys, keyDone)

	requests := make(chan request, 1)
	updateEvents := make(chan serverEvent, 2)

	var events chan serverEvent

	if !demo {
		go func() {
			dialog, err := tui.CheckForUpdate(ctx, updater.App{Name: "telega", Repository: "danilrwx/telega", Version: opts.Version})
			if err == nil && dialog != nil {
				_ = emit(ctx, updateEvents, serverEvent{kind: "updateAvailable", updateDialog: dialog})
			}
		}()
	}

	inTmux := os.Getenv("TMUX") != ""

	a := app{demo: demo, ready: demo, focused: true}

	a.startUpdate = func(d *tui.UpdateDialog) {
		go func() {
			err := installUpdate(ctx, d)
			_ = emit(ctx, updateEvents, serverEvent{kind: "installUpdate", updateDialog: d, updateError: err})
		}()
	}
	defer a.stopVoicePlayback()
	defer func() {
		if a.voice != nil {
			a.voice.discard = true
			a.voice.cancel()
			a.finishVoiceRecording(<-a.voice.done)
		}
	}()

	if inTmux && chatStatus != nil && !demo {
		pane := os.Getenv("TMUX_PANE")
		a.autoReadVisible = func() bool { return tmuxPaneVisible(ctx, pane) }
	}

	if err := tui.ReadSettings(tui.LayoutSettingsName, &a.layoutSettings); err != nil {
		a.status = "Layout settings: " + err.Error()
	}

	if !demo {
		if err := tui.ReadSettings("telega", &a.display); err != nil {
			a.status = "Settings: " + err.Error()
		}

		var savedProxy proxySettings
		if err := tui.ReadSettings(proxySettingsName, &savedProxy); err != nil {
			cfg.proxySettingsErr = errors.New("could not read proxy settings; open Proxy and save the settings again")
		} else {
			cfg.proxy, a.proxy = savedProxy, savedProxy
		}

		if startupProxy != "" {
			a.openProxyLink(startupProxy)
		}

		a.draftStore, err = tui.OpenDraftStore("telega")
		if err != nil {
			a.status = "Drafts: " + err.Error()
		}
	}

	defer a.persistDraft()
	defer a.cancelHistory()

	a.console = textConsole(os.Getenv("TERM"))
	a.textReactions = textReactions(os.Getenv("TELEGA_REACTIONS"), os.Getenv("TERM"), tmuxClientTerm(ctx, os.Getenv("TMUX_PANE")))

	var noticeChecks chan noticeCheck

	var notices, noticeFailures chan desktopNotice

	notifier, _ := exec.LookPath("notify-send")
	if !demo && notifier != "" {
		notices = make(chan desktopNotice, 16)
		if !inTmux {
			noticeFailures = make(chan desktopNotice, 1)
		}

		go notifyDesktop(ctx, notifier, notices, noticeFailures)
	}

	if demo {
		a.chats = demoChats()
		a.openChat(requests, 0)
	} else {
		a.pending = "connect"

		var connection *telegramConnection

		start := func(next config) {
			connection = startTelegramConnection(ctx, connection, func(ctx context.Context, c *telegramConnection) {
				runTelegram(ctx, next, opts.QR, c.requests, c.events, c.checks)
			})
			requests, events, noticeChecks = connection.requests, connection.events, connection.checks
		}

		start(cfg)

		a.applyProxy = func(p proxySettings) {
			changed := cfg.proxySettingsErr != nil || (cfg.proxy != p && (cfg.proxy.Enabled || p.Enabled))
			cfg.proxy, cfg.proxySettingsErr = p, nil

			if !changed {
				return
			}

			if !a.ready {
				a.clearDraft()
			}

			a.receive(requests, serverEvent{kind: "offline"})
			a.historyReconnectAttempted = false
			a.pending, a.disconnected = "connect", false

			start(cfg)
		}

		defer func() {
			cancel()

			select {
			case <-connection.done:
			case <-time.After(2 * time.Second):
			}
		}()
	}

	// Always there, drawing or not: a client started behind a multiplexer has
	// no terminal yet, and gets one that can draw when somebody looks at it.
	a.inlineImages = tui.NewImageOutput(os.Stdout)
	defer a.inlineImages.Clear()

	output := io.Writer(a.inlineImages)

	var displayedImage *tui.TerminalImage

	previewCols, previewRows := 0, 0

	closeDisplayedImage := func() {
		if displayedImage != nil {
			_, _ = io.WriteString(os.Stdout, displayedImage.Delete())
			displayedImage.Release()
			displayedImage = nil
		}
	}
	defer closeDisplayedImage()

	var chatStatusTick <-chan time.Time

	if chatStatus != nil && !demo {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()

		chatStatusTick = ticker.C
	}

	statusAvailable := false

	var screen screenPainter

	for {
		if startupLink != nil && a.dialogsLoaded && a.canOpenChatLink() {
			a.chatLink = &chatLinkDialog{}
			a.resolveChatLink(requests, *startupLink)
			startupLink = nil
		}

		if chatStatusTick != nil {
			unread, mentions, available := a.chatStatusCounts()
			if available {
				chatStatus.Publish(unread, mentions)
			} else if statusAvailable {
				chatStatus.Clear()
			}

			statusAvailable = available
		}

		w, h, err := term.GetSize(out)
		if err != nil {
			return err
		}

		a.showPendingUpdate(w, h)

		if displayedImage != nil && displayedImage != a.imagePreview {
			closeDisplayedImage()
		}

		if a.imagePreview == nil || a.imagePreview != displayedImage || w != previewCols || h != previewRows {
			if err := screen.paint(output, &a, w, h); err != nil {
				return err
			}
		}

		displayedImage, previewCols, previewRows = a.imagePreview, w, h

		viewportOK := w >= minTerminalCols && h >= minTerminalRows
		if viewportOK {
			a.markVisibleRead(requests)
		}

		a.prefetchHistory(requests)
		a.requestMissingAuthor(requests)

		if !demo {
			a.loadVisibleImages(requests)
		}

		var (
			historyReady   <-chan time.Time
			historyTimer   *time.Timer
			directoryReady <-chan time.Time
			directoryTimer *time.Timer
			presenceTimer  *time.Timer
			presenceReady  <-chan time.Time
			voiceDone      <-chan error
			playbackDone   <-chan error
		)
		if a.voice != nil {
			voiceDone = a.voice.done
		}

		if a.playback != nil {
			playbackDone = a.playback.done
		}

		if !a.historyDue.IsZero() {
			historyTimer = time.NewTimer(time.Until(a.historyDue))
			historyReady = historyTimer.C
		}

		if !a.directorySearch.due.IsZero() {
			directoryTimer = time.NewTimer(time.Until(a.directorySearch.due))
			directoryReady = directoryTimer.C
		}

		if remaining := a.presenceRemaining(); remaining > 0 {
			presenceTimer = time.NewTimer(remaining)
			presenceReady = presenceTimer.C
		}

		var (
			mentionRequests chan<- request
			mentionRequest  request
		)

		if len(a.mentionRefresh) > 0 {
			mentionRequests = requests
			mentionRequest = a.mentionRequest()
		}

		select {
		case <-ctx.Done():
			return nil
		case <-resize:
			screen = screenPainter{}
		case err := <-voiceDone:
			a.finishVoiceRecording(err)
		case err := <-playbackDone:
			a.finishVoicePlayback(err, false)
		case <-presenceReady:
		case <-chatStatusTick:
		case mentionRequests <- mentionRequest:
			clear(a.mentionRefresh)
		case <-historyReady:
			a.flushChatHistory(requests)
		case <-directoryReady:
			a.flushDirectorySearch(requests)
		case notice := <-noticeFailures:
			a.alertInTerminal(os.Stdout, notice)
		case e := <-updateEvents:
			a.receive(requests, e)
		case e := <-events:
			if e.kind == "notify" {
				a.deliverNotice(os.Stdout, notices, e.notice, inTmux)
			} else if notice := a.notification(e, viewportOK); notice.body != "" {
				select {
				case noticeChecks <- a.noticeCheck(e, notice):
				default:
				}
			}

			a.receive(requests, e)
		case k, ok := <-keys:
			if !ok || !a.input(k, requests) {
				return nil
			}

			if k.name == "focus" {
				screen = screenPainter{}
			}

			if a.voiceRequested {
				a.voiceRequested = false
				a.stopVoicePlayback()
				a.voice, err = startVoiceRecording(ctx, cfg.scratch, []string{"-f", "pulse", "-i", "default"})
				a.status = ""

				if err != nil {
					a.status = "Record voice: " + err.Error()
				}
			}

			edited := a.vimRequested || a.editAttachmentRequested
			if edited {
				screen = screenPainter{}
			}

			if a.editAttachmentRequested {
				a.editAttachmentRequested = false
				if err := a.editDraftAttachment(ctx, func(cmd *exec.Cmd) (error, error) {
					return a.runVim(cmd, in, state)
				}); err != nil {
					return err
				}
			}

			if a.vimRequested {
				a.vimRequested = false
				a.persistDraft()

				if err := a.editInVim(ctx, in, state); err != nil {
					return err
				}
			}

			select {
			case keyDone <- edited:
			case <-ctx.Done():
				return nil
			}
		}

		if historyTimer != nil {
			historyTimer.Stop()
		}

		if directoryTimer != nil {
			directoryTimer.Stop()
		}

		if presenceTimer != nil {
			presenceTimer.Stop()
		}

		a.persistDraft()

		if target := a.playTarget; target != "" {
			a.playTarget = ""
			a.playVoice(ctx, target)
		}

		if text := a.copyText; text != "" {
			a.copyText = ""
			a.status = a.copied(copyClipboard(ctx, os.Stdout, text))
			a.copyNote = ""
		}

		target, external := a.openTarget, a.openExternal != ""
		if external {
			target = a.openExternal
		}

		if target != "" {
			previewOnly := a.previewOnly
			a.openTarget, a.openExternal, a.previewOnly = "", "", false

			if !external && !previewOnly && (a.openProxyLink(target) || a.tryChatLink(requests, target)) {
				continue
			}

			if !external && filepath.IsAbs(target) && tui.ImageGraphics() {
				preview, err := tui.LoadTerminalImage(target)
				if err == nil {
					a.imagePreview, a.imagePreviewTitle = preview, filepath.Base(target)

					a.imagePreviewPath = ""
					if !previewOnly {
						a.imagePreviewPath = target
					}

					continue
				}

				if previewOnly || tui.InlineImageFile(target, "") {
					a.status = "Preview: " + err.Error()
					continue
				}
			}

			var (
				cmd *exec.Cmd
				err error
			)
			if filepath.IsAbs(target) {
				cmd, err = openAttachment(target)
			} else if safe := webLink(target, false); safe != "" {
				cmd, err = openSystem(safe)
			}

			if err != nil {
				a.imagePreview, a.imagePreviewPath = nil, ""
				a.status = err.Error()
			} else if cmd != nil {
				go func() {
					if err := cmd.Wait(); err != nil {
						_ = emit(ctx, events, serverEvent{kind: "openError", text: "System opener failed: " + target})
					}
				}()
			}
		}
	}
}

// textConsole says whether a terminal of this name is a text console: one
// that has no emoji to draw with.
func textConsole(term string) bool {
	return slices.Contains([]string{"vt100", "vt220", "linux", "rcons-color", "wsvt25"}, term)
}

// textReactions says whether reactions are written as text labels. As asked
// with TELEGA_REACTIONS, or else on a text console only: the one Telega runs
// on, or the one tmux is shown on. An empty COLORTERM used to count as a
// console too, and it is empty on every machine reached over SSH.
func textReactions(mode, term, outer string) bool {
	switch mode {
	case "text":
		return true
	case "emoji":
		return false
	}

	return textConsole(term) || textConsole(outer)
}

// tmuxClientTerm is the name of the terminal tmux is shown on, for a Telega
// in the pane; empty outside tmux and where nobody is attached.
func tmuxClientTerm(ctx context.Context, pane string) string {
	if pane == "" {
		return ""
	}

	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()

	data, err := exec.CommandContext(ctx, "tmux", "-N", "display-message", "-p", "-t", pane, "#{client_termname}").Output()
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(data))
}

// Focus escape sequences can be missing in nested tmux sessions, especially
// when they start detached. Check the current pane before sending a read.
func tmuxPaneVisible(ctx context.Context, pane string) bool {
	if pane == "" {
		return false
	}

	ctx, cancel := context.WithTimeout(ctx, 250*time.Millisecond)
	defer cancel()

	const format = "#{?session_attached,1,0}:#{window_active}:#{pane_active}"

	data, err := exec.CommandContext(ctx, "tmux", "-N", "display-message", "-p", "-t", pane, format).Output()

	return err == nil && strings.TrimSpace(string(data)) == "1:1:1"
}

func (a *app) editInVim(ctx context.Context, in int, state *term.State) error {
	draft, err := tui.NewEditorDraft(ctx, string(a.draft))

	var (
		text        string
		terminalErr error
	)

	if err == nil {
		editorErr, runErr := a.runVim(draft.Command, in, state)
		terminalErr = runErr
		text, err = draft.Finish(errors.Join(editorErr, terminalErr))
	}

	switch {
	case terminalErr != nil:
		return terminalErr
	case err != nil:
		a.status = "Editor: " + err.Error()
	default:
		text = strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(text)
		a.draft = append(a.draft[:0], []rune(text)...)
		a.draftCursor = len(a.draft)
	}

	return nil
}

func (a *app) runVim(cmd *exec.Cmd, in int, state *term.State) (editorErr, terminalErr error) {
	if err := term.Restore(in, state); err != nil {
		return nil, err
	}

	output := io.Writer(os.Stdout)
	if a.inlineImages != nil {
		output = a.inlineImages
	}

	_, _ = io.WriteString(output, leaveScreen)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr

	editorErr = cmd.Run()
	if _, err := term.MakeRaw(in); err != nil {
		return editorErr, err
	}

	_, _ = io.WriteString(output, enterScreen)

	return editorErr, nil
}
