package telega

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/danilrwx/telega/tui"
)

type proxyField int

const (
	proxyUse proxyField = iota
	proxyType
	proxyServer
	proxyPort
	proxyUsername
	proxyPassword
	proxySecret
	proxyImport
	proxySave
)

type proxyDialog struct {
	settings proxySettings
	cursor   int
	editing  bool
	input    string
	status   string
}

func (a *app) openProxyDialog() {
	p := a.proxy
	if p.Type == "" {
		p.Type = proxySOCKS
	}

	a.proxyDialog = &proxyDialog{settings: p}
}

func (a *app) openProxyLink(raw string) bool {
	p, matched, err := parseProxyLink(raw)
	if !matched || a.demo {
		return false
	}

	a.openProxyDialog()

	if err != nil {
		a.proxyDialog.status = err.Error()
	} else {
		a.proxyDialog.settings = p
		a.proxyDialog.status = "Review the proxy, then choose Save"
	}

	return true
}

func (d *proxyDialog) fields() []proxyField {
	fields := []proxyField{proxyUse, proxyType, proxyServer, proxyPort}
	if d.settings.Type == proxyMTProto {
		fields = append(fields, proxySecret)
	} else {
		fields = append(fields, proxyUsername, proxyPassword)
	}

	return append(fields, proxyImport, proxySave)
}

func (d *proxyDialog) field(f proxyField) (label string, value *string, masked bool) {
	switch f {
	case proxyServer:
		return "Server", &d.settings.Server, false
	case proxyPort:
		return "Port", &d.settings.Port, false
	case proxyUsername:
		return "Username (optional)", &d.settings.Username, false
	case proxyPassword:
		return "Password (optional)", &d.settings.Password, true
	case proxySecret:
		return "Secret", &d.settings.Secret, true
	case proxyImport:
		return "Paste a Telegram proxy link", nil, true
	default:
		return "", nil, false
	}
}

func (a *app) proxyInput(k key) {
	d := a.proxyDialog
	fields := d.fields()

	field := fields[d.cursor]
	if d.editing {
		d.status = ""

		switch k.name {
		case "escape":
			d.input, d.editing = "", false
		case "erase":
			_, n := utf8.DecodeLastRuneInString(d.input)
			d.input = d.input[:len(d.input)-n]
		case "pageup":
			d.input = ""
		case "enter", "newline":
			if field == proxyImport {
				p, matched, err := parseProxyLink(d.input)
				if !matched {
					d.status = "Paste a tg://proxy, tg://socks or t.me proxy link"
					return
				}

				if err != nil {
					d.status = err.Error()
					return
				}

				d.settings = p
				d.cursor = len(d.fields()) - 1
				d.status = "Review the proxy, then choose Save"
			} else if _, value, _ := d.field(field); value != nil {
				*value = d.input
				if field == proxyServer || field == proxyPort || field == proxySecret {
					*value = strings.TrimSpace(*value)
				}
			}

			d.input, d.editing = "", false
		case "", "paste":
			text := strings.TrimSpace(k.text)
			if k.name == "" || field == proxyUsername || field == proxyPassword {
				text = k.text
			}

			if len(d.input)+len(text) <= proxyInputLimit && !strings.ContainsFunc(text, unicode.IsControl) {
				d.input += text
			}
		}

		return
	}

	k = commandKey(k)
	switch {
	case k.name == "escape":
		a.proxyDialog = nil
	case k.name == "up" || k.text == "k":
		d.cursor = max(0, d.cursor-1)
	case k.name == "down" || k.text == "j":
		d.cursor = min(len(fields)-1, d.cursor+1)
	case k.name == "enter" || k.name == "newline" || k.text == " ":
		d.status = ""

		switch field {
		case proxyUse:
			d.settings.Enabled = !d.settings.Enabled
		case proxyType:
			if d.settings.Type == proxySOCKS {
				d.settings.Type = proxyMTProto
			} else {
				d.settings.Type = proxySOCKS
			}
		case proxySave:
			p := d.settings
			if _, err := p.resolver(); err != nil {
				d.status = err.Error()
				return
			}

			if p.Type == proxyMTProto {
				p.Username, p.Password = "", ""
			} else {
				p.Secret = ""
			}

			if err := tui.WriteSettings(proxySettingsName, p); err != nil {
				d.status = "Could not save proxy settings: " + err.Error()
				return
			}

			a.proxy, a.proxyDialog, a.settingsOpen = p, nil, false
			if a.applyProxy != nil {
				a.applyProxy(p)
			}
		default:
			d.editing = true
			if _, value, _ := d.field(field); value != nil {
				d.input = *value
			}
		}
	}
}

func (d *proxyDialog) render(width, height int, row func(string, bool, bool, bool)) {
	fields := d.fields()
	if d.editing {
		label, _, masked := d.field(fields[d.cursor])

		text := d.input
		if masked {
			text = strings.Repeat("*", min(width, utf8.RuneCountInString(text)))
		}

		row(tui.Clip(label, width), true, false, false)
		row(tui.Clip(text+"▏", width), false, false, false)

		if d.status != "" {
			row(tui.Clip(d.status, width), false, false, true)
		}

		row(tui.Clip("Enter accept  Ctrl+U clear  Esc cancel", width), false, false, true)

		return
	}

	var rows []string

	for _, field := range fields {
		switch field {
		case proxyUse:
			state := "Off"
			if d.settings.Enabled {
				state = "On"
			}

			rows = append(rows, "Use proxy  "+state)
		case proxyType:
			rows = append(rows, "Type  "+d.settings.Type)
		case proxyImport:
			rows = append(rows, "Import Telegram proxy link")
		case proxySave:
			rows = append(rows, "Save")
		default:
			label, value, masked := d.field(field)

			text := *value
			if masked && text != "" {
				text = "********"
			}

			rows = append(rows, label+"  "+text)
		}
	}

	tui.ListDialog("Proxy", rows, d.cursor, width, height, d.status, "jk choose  Enter edit  Esc back", row)
}
