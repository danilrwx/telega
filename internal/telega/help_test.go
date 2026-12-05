package telega

import (
	"bytes"
	"strings"
	"testing"

	"github.com/gotd/td/tg"
)

func TestF1ListsTheKeysOfWhereOneIs(t *testing.T) {
	requests := make(chan request, 4)
	a := app{ready: true, chats: []chat{{title: "Somebody", key: peerKey{'u', 7}}}}

	a.input(key{name: "f1"}, requests)

	if a.help == nil || a.help[0] != "Among the chats" || !strings.Contains(strings.Join(a.help, "\n"), "only chats with something unread") {
		t.Fatalf("among the chats: %q", a.help)
	}

	var screen bytes.Buffer
	if err := paint(&screen, &a, 100, 30); err != nil {
		t.Fatal(err)
	}

	if out := screen.String(); !strings.Contains(out, "Keys") || !strings.Contains(out, "refresh") {
		t.Error("the list is not on the screen")
	}

	// j and k scroll it; anything else puts it away, and is not taken for a command.
	a.input(key{text: "j"}, requests)

	if a.help == nil || a.helpIndex != 1 {
		t.Fatalf("j did not scroll: %d", a.helpIndex)
	}

	a.input(key{text: "f"}, requests)

	if a.help != nil || a.unreadOnly {
		t.Fatal("a key closed the list and was acted on as well")
	}

	a.open = true
	a.input(key{name: "f1"}, requests)

	if a.help[0] != "In a chat" || !strings.Contains(strings.Join(a.help, "\n"), "copy the text / the link to the message") {
		t.Errorf("in a chat: %q", a.help[:2])
	}

	a.help, a.composing = nil, true
	a.input(key{name: "f1"}, requests)

	if a.help[0] != "Writing" || strings.Contains(strings.Join(a.help, "\n"), "Everywhere") {
		t.Errorf("writing: %q", a.help)
	}
}

func TestSettingsAreOnSAndThePictureOfTheScreenOnAltS(t *testing.T) {
	requests := make(chan request, 4)
	c := chat{title: "News", key: peerKey{'c', 42}, input: &tg.InputPeerChannel{ChannelID: 42}}
	a := app{ready: true, chats: []chat{c}}

	// Among the chats and in a chat alike.
	for _, open := range []bool{false, true} {
		a.open, a.settingsOpen = open, false
		a.log = []message{{id: 5}}

		a.input(key{text: "S"}, requests)

		if !a.settingsOpen {
			t.Fatalf("open=%v: S did not open the settings", open)
		}

		a.input(key{text: "S"}, requests)

		if a.settingsOpen {
			t.Fatalf("open=%v: S did not close them", open)
		}
	}

	if len(requests) != 0 {
		t.Fatal("S asked for something")
	}

	a.input(key{name: "alt+s"}, requests)

	select {
	case asked := <-requests:
		if asked.kind != "screenshot" {
			t.Errorf("Alt+S asked for %q", asked.kind)
		}
	default:
		t.Error("Alt+S in a chat asked for nothing")
	}

	// Among the chats there is nowhere to put a picture.
	a.open, a.pending = false, ""
	a.input(key{name: "alt+s"}, requests)

	if len(requests) != 0 {
		t.Error("Alt+S among the chats asked for something")
	}

	// R refreshes there, as r does.
	a.input(key{text: "R"}, requests)

	select {
	case asked := <-requests:
		if asked.kind != "chats" {
			t.Errorf("R asked for %q", asked.kind)
		}
	default:
		t.Error("R asked for nothing")
	}
}

func TestYCopiesTheLinkWhereAMessageHasOne(t *testing.T) {
	for _, c := range []struct {
		chat chat
		want string
	}{
		{chat{key: peerKey{'c', 42}, username: "news"}, "https://t.me/news/7"},
		{chat{key: peerKey{'c', 42}}, "https://t.me/c/42/7"},
		{chat{key: peerKey{'u', 1}, username: "somebody"}, ""},
		{chat{key: peerKey{'g', 2}}, ""},
	} {
		a := app{ready: true, open: true, chats: []chat{c.chat}, log: []message{{id: 7}}}
		a.input(key{text: "Y"}, nil)

		if a.copyText != c.want {
			t.Errorf("%+v: %q", c.chat.key, a.copyText)
		}

		if c.want == "" && a.status != "Messages of this chat have no links" {
			t.Errorf("%+v: status %q", c.chat.key, a.status)
		}

		if c.want != "" && a.copied(nil) != "Copied the link to the message" {
			t.Errorf("said %q", a.copied(nil))
		}
	}
}
