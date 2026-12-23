package telega

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

func TestTelegramRPCDeadline(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wait := telegramRPCDeadline(telegram.InvokeFunc(func(ctx context.Context, _ bin.Encoder, _ bin.Decoder) error {
			<-ctx.Done()
			return ctx.Err()
		}))
		for _, timeout := range []time.Duration{telegramRPCTimeout, time.Second} {
			ctx := t.Context()

			if timeout < telegramRPCTimeout {
				var cancel context.CancelFunc

				ctx, cancel = context.WithTimeout(ctx, timeout)
				defer cancel()
			}

			start := time.Now()

			err := wait(ctx, nil, nil)
			if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != timeout {
				t.Fatalf("request should time out after %s, took %s and returned %v", timeout, time.Since(start), err)
			}
		}
	})
}

func TestHistoryTimeoutAndCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		wait := telegram.InvokeFunc(func(ctx context.Context, _ bin.Encoder, _ bin.Decoder) error {
			<-ctx.Done()
			return ctx.Err()
		})
		api := tg.NewClient(telegramRPCDeadline(wait))
		c := chat{input: &tg.InputPeerChat{ChatID: 8}}
		req := request{kind: "history", chat: c}

		start := time.Now()

		err := runHistoryRequest(t.Context(), api, req, &serverEvent{})
		if !errors.Is(err, errHistoryTimeout) || time.Since(start) != historyRequestTimeout {
			t.Fatalf("history should time out after %s, took %s and returned %v", historyRequestTimeout, time.Since(start), err)
		}

		historyCtx, cancel := context.WithCancel(t.Context())
		defer cancel()

		timer := time.AfterFunc(time.Second, cancel)
		defer timer.Stop()

		req.historyCtx = historyCtx

		start = time.Now()

		err = runHistoryRequest(t.Context(), api, req, &serverEvent{})
		if !errors.Is(err, context.Canceled) || time.Since(start) != time.Second {
			t.Fatalf("obsolete history request should be canceled, took %s and returned %v", time.Since(start), err)
		}
	})
}

func TestFileTransferDeadlineResetsOnProgress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()

		err := withTransferDeadline(t.Context(), func(ctx context.Context, progress func()) error {
			// A long transfer can keep running as long as it is making progress.
			for range 3 {
				time.Sleep(transferIdleTimeout / 2)
				progress()
			}

			<-ctx.Done()

			return ctx.Err()
		})
		if !errors.Is(err, errTransferTimeout) || time.Since(start) != 5*transferIdleTimeout/2 {
			t.Fatalf("transfer deadline should follow the last progress, took %s and returned %v", time.Since(start), err)
		}
	})
}

func TestHistoryTimeoutReconnectsAndReopensChat(t *testing.T) {
	c := chat{key: peerKey{'u', 8}, input: &tg.InputPeerUser{UserID: 8}}
	a := app{ready: true, open: true, chats: []chat{c}, pending: "history"}
	out := make(chan request, 1)
	timeout := serverEvent{kind: "historyTimeout", text: errHistoryTimeout.Error()}

	a.receive(out, timeout)

	if len(out) != 1 || (<-out).kind != "reconnect" || a.pending != "reconnect" {
		t.Fatal("expected an automatic reconnect")
	}

	a.receive(out, serverEvent{kind: "ready"})
	<-out
	a.receive(out, serverEvent{kind: "chats"})

	if len(out) != 1 {
		t.Fatal("expected the chat to reopen even when missing from the refreshed page")
	}

	reopened := <-out
	if reopened.kind != "history" || reopened.chat.key != c.key {
		t.Fatalf("wrong chat reopened: %+v", reopened)
	}

	a.receive(out, timeout)

	if len(out) != 0 || !a.disconnected || a.pending != "" || a.status != timeout.text {
		t.Fatal("a second timeout should stop automatic attempts and leave the manual reconnect available")
	}
}

func TestConnectionWatchReportsSilentReconnect(t *testing.T) {
	events := make(chan serverEvent, 1)
	w := &connectionWatch{ctx: t.Context(), events: events}

	w.state(telegram.ConnectionStateConnecting)
	w.state(telegram.ConnectionStateReady)
	w.announced.Store(true)

	select {
	case e := <-events:
		t.Fatalf("the first connection is not a reconnect, got %+v", e)
	default:
	}

	w.state(telegram.ConnectionStateDisconnected)
	w.state(telegram.ConnectionStateConnecting)
	w.state(telegram.ConnectionStateReady)

	select {
	case e := <-events:
		if e.kind != "reconnected" {
			t.Fatalf("expected a reconnect event, got %q", e.kind)
		}
	case <-time.After(time.Second):
		t.Fatal("a connection replaced after a drop should be reported")
	}
}

func TestRequestsQueuedBeforeOfflineAreAnswered(t *testing.T) {
	requests := make(chan request, 2)
	events := make(chan serverEvent, 2)

	requests <- request{kind: "history"}

	requests <- request{kind: "reconnect"}

	if err := waitForReconnect(t.Context(), requests, events, "offline", "lost connection"); err != nil {
		t.Fatal(err)
	}

	select {
	case e := <-events:
		if e.kind != "offline" || e.text != "lost connection" {
			t.Fatalf("a queued request should be answered with the failure again, got %+v", e)
		}
	default:
		t.Fatal("a request queued before the reconnect should not be dropped silently")
	}
}

func TestSilentReconnectRefreshesChatsAndOpenChat(t *testing.T) {
	c := chat{key: peerKey{'u', 8}, input: &tg.InputPeerUser{UserID: 8}}
	out := make(chan request, 1)
	a := app{ready: true, open: true, chats: []chat{c}, pending: "history"}

	a.receive(out, serverEvent{kind: "reconnected"})

	req := <-out
	if req.kind != "chats" || a.pending != "chats" {
		t.Fatalf("expected the chat list to be reloaded, got %+v with pending %q", req, a.pending)
	}

	a.receive(out, serverEvent{kind: "chats"})

	reopened := <-out
	if reopened.kind != "history" || reopened.chat.key != c.key {
		t.Fatalf("expected the open chat to be reloaded, got %+v", reopened)
	}
}

func TestSilentReconnectLeavesOtherOperationsAlone(t *testing.T) {
	c := chat{key: peerKey{'u', 8}, input: &tg.InputPeerUser{UserID: 8}}
	out := make(chan request, 1)
	a := app{ready: true, open: true, chats: []chat{c}, pending: "send"}

	a.receive(out, serverEvent{kind: "reconnected"})

	if len(out) != 0 || a.pending != "send" {
		t.Fatalf("a send in flight should not be replaced: pending %q, queued %d", a.pending, len(out))
	}
}
