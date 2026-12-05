package telega

import (
	"fmt"
	"strconv"
	"strings"
)

// helpKeys is every key of one place: what is pressed and what it does. The
// places share their first rows, so that a key means one thing wherever it is.
type helpKey struct{ keys, does string }

var (
	helpEverywhere = []helpKey{
		{"F1", "this list"},
		{"Ctrl+N  Ctrl+P", "the next and the previous chat"},
		{"Ctrl+K", "find a chat by its name or @username"},
		{"?  Ctrl+F", "search this chat / all chats"},
		{"S", "settings"},
		{"Esc  h", "back"},
		{"Ctrl+C", "once: back; twice in a row: quit"},
	}

	helpChatList = []helpKey{
		{"j  k", "move"},
		{"l  Enter", "open the chat"},
		{"f", "only chats with something unread"},
		{"u  U", "the next and the previous unread chat"},
		{"Tab  Shift+Tab", "Chats, Archive and folders"},
		{"[  ]", "the page of chats before and after"},
		{"x", "pin, notifications, copy the chat's link"},
		{"A", "archive the chat or take it back"},
		{"L", "open a username or a t.me link"},
		{"R", "refresh"},
		{"q", "quit, or put Telega away where it is kept running"},
	}

	helpChat = []helpKey{
		{"j  k", "the message below and above"},
		{"PgUp  PgDn", "eight messages at once"},
		{"i", "write"},
		{"r  R", "reply / reply with a quote"},
		{"e", "edit your message"},
		{"d  D", "delete for yourself / for everyone"},
		{"f", "forward"},
		{"Space", "mark messages, to forward or delete several"},
		{"y  Y", "copy the text / the link to the message"},
		{"o  O", "open the attachment / the links"},
		{"v", "show what is hidden in the message"},
		{"V", "the chat's photos, files, links and voice"},
		{"z  Z", "react / who reacted"},
		{"a", "attach a file"},
		{"Alt+S", "attach a picture of a part of the screen"},
		{"Alt+V", "record a voice message"},
		{"m", "mark as read up to this message"},
		{"u", "the first unread message"},
		{"J  H", "the message this one replies to / back from it"},
		{"F", "where a forwarded message came from"},
		{"n  N", "the next and the previous match of a search"},
		{"t", "the topics of a forum"},
		{"c", "the comments of a channel post"},
		{"x", "pinned messages, pin or unpin"},
	}

	helpComposer = []helpKey{
		{"Enter", "send"},
		{"Ctrl+J", "a new line"},
		{"Esc", "leave, and keep the draft"},
		{"Ctrl+X", "write in your editor"},
		{"Ctrl+V", "paste text or a picture"},
		{"Alt+A", "attach a file"},
		{"Ctrl+O", "what is attached to the draft"},
		{"Ctrl+G", "do not reply to anything"},
		{"Ctrl+A  Ctrl+E", "the start and the end of the line"},
		{"Ctrl+W", "delete the word to the left"},
		{"Alt+V", "record a voice message"},
	}
)

// helpRows is the list for where one is now: writing, in a chat, or among the
// chats.
func (a *app) helpRows() []string {
	title, keys := "Among the chats", helpChatList

	switch {
	case a.composing:
		title, keys = "Writing", helpComposer
	case a.open:
		title, keys = "In a chat", helpChat
	}

	rows := []string{title}
	rows = append(rows, formatHelp(keys)...)

	if !a.composing {
		rows = append(rows, "", "Everywhere")
		rows = append(rows, formatHelp(helpEverywhere)...)
	}

	return rows
}

func formatHelp(keys []helpKey) []string {
	rows := make([]string, len(keys))
	for i, k := range keys {
		rows[i] = fmt.Sprintf("  %-16s %s", k.keys, k.does)
	}

	return rows
}

// messageAddress is the address of a message, where it has one: in a channel or a
// group that is one underneath. A chat with a person and a small group have no
// addresses for their messages.
func messageAddress(c chat, id int) (string, bool) {
	if c.key.kind != 'c' || id <= 0 {
		return "", false
	}

	if c.username != "" {
		return "https://t.me/" + c.username + "/" + strconv.Itoa(id), true
	}

	return "https://t.me/c/" + strconv.FormatInt(c.key.id, 10) + "/" + strconv.Itoa(id), true
}

func (a *app) copyMessageLink() {
	if len(a.log) == 0 {
		return
	}

	link, ok := messageAddress(a.currentChat(), a.log[a.offset].id)
	if !ok {
		a.status = "Messages of this chat have no links"

		return
	}

	a.copyText, a.copyNote = link, "Copied the link to the message"
}

// copied says what was put on the clipboard.
func (a *app) copied(err error) string {
	if err != nil {
		return err.Error()
	}

	if note := strings.TrimSpace(a.copyNote); note != "" {
		return note
	}

	return "Copied message text"
}
