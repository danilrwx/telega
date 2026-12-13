package telega

import (
	"context"
	"net"

	"github.com/gotd/td/telegram/dcs"
	"github.com/gotd/td/transport"
)

type mtProxyResolver struct {
	address string
	secret  []byte
}

func (r mtProxyResolver) Primary(ctx context.Context, dc int, list dcs.List) (transport.Conn, error) {
	return r.connect(ctx, dc, list, dcs.Resolver.Primary)
}

func (r mtProxyResolver) MediaOnly(ctx context.Context, dc int, list dcs.List) (transport.Conn, error) {
	return r.connect(ctx, dc, list, dcs.Resolver.MediaOnly)
}

func (r mtProxyResolver) CDN(ctx context.Context, dc int, list dcs.List) (transport.Conn, error) {
	return r.connect(ctx, dc, list, dcs.Resolver.CDN)
}

func (r mtProxyResolver) connect(ctx context.Context, dc int, list dcs.List, resolve func(dcs.Resolver, context.Context, int, dcs.List) (transport.Conn, error)) (transport.Conn, error) {
	ctx, cancel := context.WithTimeout(ctx, telegramRPCTimeout)
	defer cancel()

	// gotd's MTProxy handshake can block on the raw connection after dialing.
	// Close it on cancellation until the handshake hands it off to gotd.
	var (
		stop   func() bool
		dialer net.Dialer
	)

	resolver, err := dcs.MTProxy(r.address, r.secret, dcs.MTProxyOptions{
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			c, err := dialer.DialContext(ctx, network, address)
			if err == nil {
				stop = context.AfterFunc(ctx, func() { _ = c.Close() })
			}

			return c, err
		},
	})
	if err != nil {
		return nil, err
	}

	c, err := resolve(resolver, ctx, dc, list)
	if stop != nil && !stop() {
		return nil, ctx.Err()
	}

	return c, err
}
