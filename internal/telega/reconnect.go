package telega

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

const (
	telegramRPCTimeout    = 45 * time.Second
	historyRequestTimeout = 12 * time.Second
	transferIdleTimeout   = 90 * time.Second
)

var (
	errHistoryTimeout  = errors.New("loading chat history timed out")
	errConnectTimeout  = errors.New("connecting to Telegram timed out")
	errTransferTimeout = errors.New("file transfer timed out without progress")
)

func telegramRPCDeadline(next tg.Invoker) telegram.InvokeFunc {
	return func(ctx context.Context, input bin.Encoder, output bin.Decoder) error {
		ctx, cancel := context.WithTimeout(ctx, telegramRPCTimeout)
		defer cancel()

		return next.Invoke(ctx, input, output)
	}
}

func fileDCWithTimeout(ctx context.Context, client *telegram.Client, dc int) (tg.Invoker, error) {
	ctx, cancel := context.WithTimeout(ctx, telegramRPCTimeout)
	defer cancel()

	return client.FileDC(ctx, dc)
}

func withTransferDeadline(ctx context.Context, transfer func(context.Context, func()) error) error {
	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)

	timer := time.AfterFunc(transferIdleTimeout, func() { cancel(errTransferTimeout) })
	defer timer.Stop()

	err := transfer(ctx, func() { timer.Reset(transferIdleTimeout) })
	if err != nil && errors.Is(context.Cause(ctx), errTransferTimeout) {
		return errTransferTimeout
	}

	return err
}

// A replacement gets new channels so queued requests and late events from
// the old route cannot cross into the new connection.
type telegramConnection struct {
	requests chan request
	events   chan serverEvent
	checks   chan noticeCheck
	stop     context.CancelFunc
	done     chan struct{}
}

func startTelegramConnection(ctx context.Context, previous *telegramConnection, run func(context.Context, *telegramConnection)) *telegramConnection {
	ctx, stop := context.WithCancel(ctx)
	c := &telegramConnection{
		requests: make(chan request, 1),
		events:   make(chan serverEvent, 24),
		checks:   make(chan noticeCheck, 16),
		stop:     stop,
		done:     make(chan struct{}),
	}

	if previous != nil {
		previous.stop()
	}

	go func() {
		defer close(c.done)
		defer stop()

		if previous != nil {
			<-previous.done
		}

		if ctx.Err() == nil {
			run(ctx, c)
		}
	}()

	return c
}

func runTelegram(ctx context.Context, cfg config, qr bool, requests <-chan request, events chan<- serverEvent, checks <-chan noticeCheck) {
	for {
		err := telegramLoop(ctx, cfg, qr, requests, events, checks)
		if ctx.Err() != nil || err == nil {
			return
		}

		kind, message := "offline", err.Error()
		switch {
		case errors.Is(err, errHistoryTimeout):
			kind, message = "historyTimeout", errHistoryTimeout.Error()
		case errors.Is(err, errConnectTimeout):
			message = errConnectTimeout.Error()
			if cfg.proxy.Enabled {
				message = "Connecting to Telegram through the proxy timed out"
			}
		}

		if emit(ctx, events, serverEvent{kind: kind, text: message}) != nil {
			return
		}

		if waitForReconnect(ctx, requests, events, kind, message) != nil {
			return
		}
	}
}

// waitForReconnect waits until the app asks for a reconnect. A request that
// was queued before the connection went away is answered with the same failure
// again, so nothing the app waits for stays pending.
func waitForReconnect(ctx context.Context, requests <-chan request, events chan<- serverEvent, kind, message string) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case req := <-requests:
			if req.kind == "reconnect" {
				return nil
			}

			if err := emit(ctx, events, serverEvent{kind: kind, text: message}); err != nil {
				return err
			}
		}
	}
}

// connectionWatch reports a connection that gotd replaced on its own, without
// the app asking for it: after a sleep the transport dies, gotd reconnects
// silently, and the app is left with the chat list and history from before.
type connectionWatch struct {
	ctx       context.Context
	events    chan<- serverEvent
	announced atomic.Bool
	dropped   atomic.Bool
}

func (w *connectionWatch) state(state telegram.ConnectionState) {
	switch state {
	case telegram.ConnectionStateDisconnected:
		w.dropped.Store(true)
	case telegram.ConnectionStateReady:
		if w.dropped.CompareAndSwap(true, false) && w.announced.Load() {
			go func() { _ = emit(w.ctx, w.events, serverEvent{kind: "reconnected"}) }()
		}
	}
}
