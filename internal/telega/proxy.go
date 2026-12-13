package telega

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"unicode"

	"github.com/gotd/td/telegram/dcs"
	"golang.org/x/net/proxy"
)

const (
	proxySettingsName = "telega-proxy"
	proxySOCKS        = "SOCKS5"
	proxyMTProto      = "MTProto"
	proxyInputLimit   = 4096
)

type proxySettings struct {
	Enabled  bool   `json:"enabled"`
	Type     string `json:"type"`
	Server   string `json:"server"`
	Port     string `json:"port"`
	Username string `json:"username,omitempty"`
	Password string `json:"password,omitempty"`
	Secret   string `json:"secret,omitempty"`
}

func validProxyHost(host string) bool {
	if net.ParseIP(host) != nil {
		return true
	}

	host = strings.TrimSuffix(host, ".")
	if len(host) > 253 {
		return false
	}

	for label := range strings.SplitSeq(host, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}

		for _, c := range label {
			if (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '-' {
				return false
			}
		}
	}

	return true
}

func (p proxySettings) resolver() (dcs.Resolver, error) {
	if !p.Enabled {
		return nil, nil
	}

	host := p.Server
	if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
		host = host[1 : len(host)-1]
	}

	if !validProxyHost(host) {
		return nil, errors.New("enter a proxy hostname or IP address")
	}

	port, err := strconv.ParseUint(p.Port, 10, 16)
	if err != nil || port == 0 {
		return nil, errors.New("enter a proxy port from 1 to 65535")
	}

	address := net.JoinHostPort(host, strconv.FormatUint(port, 10))

	switch p.Type {
	case proxySOCKS:
		var auth *proxy.Auth

		if p.Username != "" || p.Password != "" {
			if p.Username == "" || p.Password == "" || len(p.Username) > 255 || len(p.Password) > 255 ||
				strings.ContainsFunc(p.Username+p.Password, unicode.IsControl) {
				return nil, errors.New("enter both SOCKS5 credentials (up to 255 bytes each), or leave both blank")
			}

			auth = &proxy.Auth{User: p.Username, Password: p.Password}
		}

		dialer, err := proxy.SOCKS5("tcp", address, auth, &net.Dialer{})
		if err != nil {
			return nil, err
		}

		return dcs.Plain(dcs.PlainOptions{Dial: dialer.(proxy.ContextDialer).DialContext}), nil
	case proxyMTProto:
		secret, err := hex.DecodeString(p.Secret)
		if err != nil {
			encoding := base64.RawURLEncoding
			if strings.HasSuffix(p.Secret, "=") {
				encoding = base64.URLEncoding
			}

			if !strings.ContainsFunc(p.Secret, unicode.IsSpace) {
				secret, err = encoding.Strict().DecodeString(p.Secret)
			}
		}

		if err == nil && len(secret) <= 17+253 {
			if _, err := dcs.MTProxy(address, secret, dcs.MTProxyOptions{}); err == nil {
				return mtProxyResolver{address: address, secret: secret}, nil
			}
		}

		return nil, errors.New("enter a valid MTProto secret")
	default:
		return nil, errors.New("choose SOCKS5 or MTProto")
	}
}

// parseProxyLink reports whether the URL is a proxy link even when its settings are invalid.
func parseProxyLink(raw string) (proxySettings, bool, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return proxySettings{}, false, errors.New("invalid Telegram proxy link")
	}

	var kind string

	switch {
	case u.Scheme == "tg" && u.Path == "":
		kind = u.Host
	case (u.Scheme == "https" || u.Scheme == "http") && strings.EqualFold(u.Host, "t.me"):
		kind = strings.TrimPrefix(u.Path, "/")
	}

	p := proxySettings{Enabled: true}

	switch kind {
	case "socks":
		p.Type = proxySOCKS
	case "proxy":
		p.Type = proxyMTProto
	default:
		return proxySettings{}, false, nil
	}

	q, err := url.ParseQuery(u.RawQuery)
	if err != nil || len(raw) > proxyInputLimit || u.User != nil || strings.Contains(raw, "#") {
		return proxySettings{}, true, errors.New("invalid Telegram proxy link")
	}

	for _, field := range []string{"server", "port", "user", "pass", "secret"} {
		if len(q[field]) > 1 {
			return proxySettings{}, true, errors.New("invalid Telegram proxy link")
		}
	}

	p.Server, p.Port = q.Get("server"), q.Get("port")
	if p.Type == proxySOCKS {
		p.Username, p.Password = q.Get("user"), q.Get("pass")
	} else {
		p.Secret = q.Get("secret")
	}

	_, err = p.resolver()

	return p, true, err
}
