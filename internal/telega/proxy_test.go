package telega

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danilrwx/telega/tui"
	"github.com/gotd/td/telegram/dcs"
	"github.com/gotd/td/tg"
)

const testProxySecret = "ee852380f362a09343efb4690c4e17862e676f6f676c652e636f6d"

func TestParseProxyLink(t *testing.T) {
	secret, _ := hex.DecodeString(testProxySecret)
	for _, tc := range []struct {
		raw  string
		want proxySettings
	}{
		{"tg://socks?server=%5B%3A%3A1%5D&port=1080&user=alice&pass=a%2Bb", proxySettings{Enabled: true, Type: proxySOCKS, Server: "[::1]", Port: "1080", Username: "alice", Password: "a+b"}},
		{"https://t.me/proxy?server=proxy.example&port=443&secret=" + testProxySecret, proxySettings{Enabled: true, Type: proxyMTProto, Server: "proxy.example", Port: "443", Secret: testProxySecret}},
		{"tg://proxy?server=p&port=443&secret=" + base64.RawURLEncoding.EncodeToString(secret), proxySettings{Enabled: true, Type: proxyMTProto, Server: "p", Port: "443", Secret: base64.RawURLEncoding.EncodeToString(secret)}},
	} {
		if got, matched, err := parseProxyLink(tc.raw); !matched || err != nil || got != tc.want {
			t.Errorf("unexpected parsed proxy: matched=%v, err=%v", matched, err)
		}
	}

	for _, raw := range []string{
		"tg://socks?server=p&port=65536", "tg://socks?server=p&port=0",
		"tg://socks?server=p&server=q&port=1080", "tg://socks?server=p&port=1080&user=only",
		"tg://socks?server=p/path&port=1080", "tg://proxy?server=p&port=443&secret=private-invalid-secret",
	} {
		if _, matched, err := parseProxyLink(raw); !matched || err == nil || strings.Contains(err.Error(), "private-invalid-secret") {
			t.Errorf("invalid proxy accepted or disclosed: %v", err)
		}
	}

	for _, raw := range []string{"tg://resolve?domain=chat", "https://t.me.example/socks?server=p&port=1080"} {
		if _, matched, _ := parseProxyLink(raw); matched {
			t.Errorf("unrelated URL matched: %q", raw)
		}
	}
}

func TestProxyDialogBeforeLogin(t *testing.T) {
	config := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", config)

	var applied []proxySettings

	a := app{prompt: "Two-step password", masked: true, applyProxy: func(p proxySettings) { applied = append(applied, p) }}
	press := func(name, text string) { a.input(key{name: name, text: text}, nil) }
	press("", "S")

	if a.proxyDialog != nil || string(a.draft) != "S" {
		t.Fatal("S should remain printable in the login prompt")
	}

	press("f2", "")

	if a.proxyDialog == nil {
		t.Fatal("F2 did not open proxy settings before login")
	}

	for range 6 {
		press("down", "")
	}

	press("enter", "")
	press("paste", "tg://socks?server=proxy.example&port=1080&user=alice&pass=private-password")

	for _, line := range a.dialogPopup(90, 24).Lines {
		if strings.Contains(line, "private-password") {
			t.Fatal("proxy popup displayed a password")
		}
	}

	press("enter", "")

	if len(applied) != 0 || !a.proxyDialog.settings.Enabled {
		t.Fatal("import should stage the proxy without applying it")
	}

	press("enter", "")

	var saved proxySettings
	if err := tui.ReadSettings(proxySettingsName, &saved); err != nil || len(applied) != 1 || saved != applied[0] || !saved.Enabled {
		t.Fatalf("proxy was not saved and applied: %v", err)
	}

	info, err := os.Stat(filepath.Join(config, proxySettingsName, "settings.json"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("proxy settings must be owner-only: %v", err)
	}

	press("f2", "")
	press("enter", "")

	for range 7 {
		press("down", "")
	}

	press("enter", "")

	if len(applied) != 2 || applied[1].Enabled || applied[1].Server != "proxy.example" {
		t.Fatal("disabling the proxy should retain its settings")
	}
}

func testProxyListener(t *testing.T) (*net.TCPListener, proxySettings) {
	t.Helper()

	l, err := net.ListenTCP("tcp4", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = l.Close() })

	_ = l.SetDeadline(time.Now().Add(3 * time.Second))
	host, port, _ := net.SplitHostPort(l.Addr().String())

	return l, proxySettings{Enabled: true, Server: host, Port: port}
}

func TestSOCKSProxyTransport(t *testing.T) {
	l, p := testProxyListener(t)
	p.Type, p.Username, p.Password = proxySOCKS, "user", "pass"

	resolver, err := p.resolver()
	if err != nil {
		t.Fatal(err)
	}

	served := make(chan error, 1)
	go func() {
		served <- func() error {
			c, err := l.AcceptTCP()
			if err != nil {
				return err
			}
			defer func() { _ = c.Close() }()

			_ = c.SetDeadline(time.Now().Add(3 * time.Second))

			for _, step := range []struct{ read, reply []byte }{
				{[]byte{5, 2, 0, 2}, []byte{5, 2}},
				{[]byte("\x01\x04user\x04pass"), []byte{1, 0}},
				{[]byte{5, 1, 0, 1, 203, 0, 113, 9, 1, 187}, []byte{5, 0, 0, 1, 127, 0, 0, 1, 0, 0}},
			} {
				got := make([]byte, len(step.read))
				if _, err := io.ReadFull(c, got); err != nil {
					return err
				}

				if !bytes.Equal(got, step.read) {
					return fmt.Errorf("unexpected SOCKS handshake request: %x", got)
				}

				if _, err := c.Write(step.reply); err != nil {
					return err
				}
			}

			var transportHeader [1]byte

			_, err = io.ReadFull(c, transportHeader[:])

			return err
		}()
	}()

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()

	list := dcs.List{Options: []tg.DCOption{{ID: 2, IPAddress: "203.0.113.9", Port: 443}}}
	conn, err := resolver.Primary(ctx, 2, list)

	if handshakeErr := <-served; handshakeErr != nil {
		t.Fatal(handshakeErr)
	}

	if err != nil {
		t.Fatal(err)
	}

	_ = conn.Close()
}

func TestProxyDoesNotFallBackToDirect(t *testing.T) {
	dc, _ := testProxyListener(t)
	unavailable, p := testProxyListener(t)
	_ = unavailable.Close()
	p.Type = proxySOCKS

	resolver, err := p.resolver()
	if err != nil {
		t.Fatal(err)
	}

	addr := dc.Addr().(*net.TCPAddr)
	list := dcs.List{Options: []tg.DCOption{{ID: 2, IPAddress: addr.IP.String(), Port: addr.Port}}}

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()

	if conn, err := resolver.Primary(ctx, 2, list); err == nil {
		_ = conn.Close()

		t.Fatal("an unavailable proxy must not fall back to the reachable direct address")
	}
}

func TestMTProxyHandshakeCancellation(t *testing.T) {
	l, p := testProxyListener(t)
	p.Type, p.Secret = proxyMTProto, testProxySecret

	resolver, err := p.resolver()
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()

	finished := make(chan error, 1)

	go func() {
		_, err := resolver.Primary(ctx, 2, dcs.List{})
		finished <- err
	}()

	c, err := l.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = c.Close() }()

	_ = c.SetDeadline(time.Now().Add(3 * time.Second))

	var hello [1]byte
	if _, err := io.ReadFull(c, hello[:]); err != nil || hello[0] != 22 {
		t.Fatalf("expected a Fake TLS ClientHello, got %x: %v", hello, err)
	}

	cancel()

	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("MTProxy handshake did not stop on cancellation")
	}
}

func TestProxyReconnectReplacesChannels(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()

	started := make(chan struct{})

	old := startTelegramConnection(ctx, nil, func(ctx context.Context, c *telegramConnection) {
		c.events <- serverEvent{kind: "old"}

		close(started)
		<-ctx.Done()
	})
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("first connection did not start")
	}

	old.requests <- request{kind: "login", text: "old code"}

	next := startTelegramConnection(ctx, old, func(ctx context.Context, c *telegramConnection) {
		select {
		case <-old.done:
		default:
			t.Error("new connection started before the old one stopped")
		}

		if len(c.requests) != 0 {
			t.Error("new connection inherited old requests")
		}

		c.events <- serverEvent{kind: "new"}
	})
	select {
	case event := <-next.events:
		if event.kind != "new" {
			t.Fatal("new connection inherited old events")
		}
	case <-ctx.Done():
		t.Fatal("replacement connection did not start")
	}
}
