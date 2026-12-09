package telega

import (
	"context"
	"errors"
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
		}

		if emit(ctx, events, serverEvent{kind: kind, text: message}) != nil {
			return
		}

	wait:
		for {
			select {
			case <-ctx.Done():
				return
			case req := <-requests:
				if req.kind == "reconnect" {
					break wait
				}
			}
		}
	}
}
