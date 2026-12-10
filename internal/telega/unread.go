package telega

import (
	"context"
	"fmt"
	"slices"

	"github.com/gotd/td/tg"
)

type unreadState struct {
	count, mentions, inboxID, topID int
	marked, pinned                  bool
	mentionsTopID                   int
}

func dialogUnread(d *tg.Dialog) unreadState {
	return unreadState{
		count: d.UnreadCount, mentions: d.UnreadMentionsCount, inboxID: d.ReadInboxMaxID,
		topID: d.TopMessage, marked: d.UnreadMark, pinned: d.Pinned,
	}
}

func (u unreadState) any() bool {
	return u.count > 0 || u.mentions > 0 || u.marked
}

func (u unreadState) badge() string {
	if u.mentions > 0 {
		if u.count == 0 {
			return "@"
		}

		return unreadCount(u.count) + "@"
	}

	if u.count > 0 {
		return unreadCount(u.count)
	}

	if u.marked {
		return "•"
	}

	return ""
}

func unreadCount(n int) string {
	if n > 999 {
		return "999+"
	}

	return fmt.Sprint(n)
}

// chatStatusCounts includes all chats on the loaded page, independent of UI filters.
func (a *app) chatStatusCounts() (unread, mentions int, available bool) {
	if a.demo || !a.ready || !a.dialogsLoaded {
		return 0, 0, false
	}

	for _, c := range a.chats {
		if c.unread.any() {
			unread++
		}

		mentions += max(0, c.unread.mentions)
	}

	return unread, mentions, true
}

func (a *app) nextUnread(step int) {
	indexes := a.visibleChats()
	if len(indexes) == 0 {
		return
	}

	position := slices.Index(indexes, a.selected)
	if position < 0 {
		position = 0
	}

	for i := range indexes {
		next := indexes[(position+step*(i+1)+len(indexes))%len(indexes)]
		if a.chats[next].unread.any() {
			a.selected, a.status = next, ""
			return
		}
	}

	a.status = "No unread chats"
}

func (a *app) newChatMessage(e serverEvent) {
	i := slices.IndexFunc(a.chats, func(c chat) bool { return c.key == e.chat })
	if i < 0 {
		return
	}

	msg := e.log[0]

	state := &a.chats[i].unread
	if msg.id <= state.topID {
		return
	}

	state.topID = msg.id
	if !msg.out && msg.id > state.inboxID {
		state.count++
		if msg.mentioned && msg.id > state.mentionsTopID {
			state.mentions++
		}
	}

	if state.pinned {
		return
	}

	first := slices.IndexFunc(a.chats, func(c chat) bool { return !c.unread.pinned })
	if first < 0 || i <= first {
		return
	}

	selected, moved := a.chats[a.selected].key, a.chats[i]
	copy(a.chats[first+1:i+1], a.chats[first:i])
	a.chats[first] = moved
	a.selected = slices.IndexFunc(a.chats, func(c chat) bool { return c.key == selected })
}

func registerReadContentsUpdates(dispatch tg.UpdateDispatcher, events chan<- serverEvent) {
	dispatch.OnReadMessagesContents(func(ctx context.Context, _ tg.Entities, _ *tg.UpdateReadMessagesContents) error {
		return emit(ctx, events, serverEvent{kind: "readContents"})
	})
	dispatch.OnChannelReadMessagesContents(func(ctx context.Context, _ tg.Entities, update *tg.UpdateChannelReadMessagesContents) error {
		return emit(ctx, events, serverEvent{kind: "readContents", chat: peerKey{'c', update.ChannelID}})
	})
}

func (a *app) queueMentionRefresh(c chat) {
	if c.input == nil || c.unread.mentions == 0 {
		return
	}

	if a.mentionRefresh == nil {
		a.mentionRefresh = make(map[peerKey]chat)
	}

	a.mentionRefresh[c.key] = c
}

func (a *app) mentionRequest() request {
	req := request{kind: "refreshMentions", mentionPeers: make([]tg.InputDialogPeerClass, 0, len(a.mentionRefresh))}
	for _, c := range a.mentionRefresh {
		req.mentionPeers = append(req.mentionPeers, &tg.InputDialogPeer{Peer: c.input})
	}

	return req
}

func fetchMentionCounts(ctx context.Context, api *tg.Client, peers []tg.InputDialogPeerClass) []chat {
	ctx, cancel := context.WithTimeout(ctx, historyRequestTimeout)
	defer cancel()

	result, err := api.MessagesGetPeerDialogs(ctx, peers)
	if err != nil {
		return nil
	}

	counts := make([]chat, 0, len(result.Dialogs))
	for _, dialog := range result.Dialogs {
		if d, ok := dialog.(*tg.Dialog); ok {
			counts = append(counts, chat{key: keyFor(d.Peer), unread: dialogUnread(d)})
		}
	}

	return counts
}

func (a *app) receiveMentionCounts(chats []chat) {
	for _, c := range chats {
		i := slices.IndexFunc(a.chats, func(loaded chat) bool { return loaded.key == c.key })
		if i < 0 {
			continue
		}

		current := &a.chats[i].unread
		if c.unread.topID >= max(current.topID, current.mentionsTopID) && c.unread.inboxID >= current.inboxID {
			// A snapshot can already include messages whose live updates are still in flight.
			current.mentions, current.mentionsTopID = c.unread.mentions, c.unread.topID
		}
	}
}

func markRead(ctx context.Context, api *tg.Client, req request) (unreadState, error) {
	ctx, cancel := context.WithTimeout(ctx, historyRequestTimeout)
	defer cancel()

	if req.chat.threadID != 0 {
		ok, err := api.MessagesReadDiscussion(ctx, &tg.MessagesReadDiscussionRequest{
			Peer: req.chat.input, MsgID: req.chat.threadID, ReadMaxID: req.anchor,
		})
		if err != nil {
			return unreadState{}, err
		}

		if !ok {
			return unreadState{}, fmt.Errorf("marking the thread as read was declined")
		}

		state := req.chat.unread

		state.inboxID = max(state.inboxID, req.anchor)
		if req.anchor >= state.topID {
			state.count, state.mentions = 0, 0
		}

		return state, nil
	}

	peer := &tg.InputDialogPeer{Peer: req.chat.input}
	switch input := req.chat.input.(type) {
	case *tg.InputPeerChannel:
		ok, err := api.ChannelsReadHistory(ctx, &tg.ChannelsReadHistoryRequest{
			Channel: &tg.InputChannel{ChannelID: input.ChannelID, AccessHash: input.AccessHash},
			MaxID:   req.anchor,
		})
		if err != nil {
			return unreadState{}, err
		}

		if !ok {
			return unreadState{}, fmt.Errorf("marking the channel as read was declined")
		}
	default:
		if _, err := api.MessagesReadHistory(ctx, &tg.MessagesReadHistoryRequest{Peer: input, MaxID: req.anchor}); err != nil {
			return unreadState{}, err
		}
	}

	if req.chat.unread.marked {
		if _, err := api.MessagesMarkDialogUnread(ctx, &tg.MessagesMarkDialogUnreadRequest{Peer: peer}); err != nil {
			return unreadState{}, err
		}
	}

	result, err := api.MessagesGetPeerDialogs(ctx, []tg.InputDialogPeerClass{peer})
	if err != nil {
		return unreadState{}, err
	}

	for _, dialog := range result.Dialogs {
		if d, ok := dialog.(*tg.Dialog); ok && keyFor(d.Peer) == req.chat.key {
			return dialogUnread(d), nil
		}
	}

	return unreadState{}, fmt.Errorf("missing read status in the Telegram response")
}

func (a *app) markVisibleRead(out chan<- request) {
	if a.demo || !a.canSeeHistory() || a.offset != 0 || a.newerTrimmed || len(a.log) == 0 ||
		a.pending != "" || a.autoReadPending || a.prefetching || a.authorLookup {
		return
	}

	current := a.currentChat()
	unread := current.unread

	anchor := a.log[0].id
	if unread.count == 0 && !unread.marked || anchor < unread.topID || anchor <= unread.inboxID && !unread.marked {
		return
	}

	target := chatPosition{chat: current.key, id: anchor}
	if target == a.lastAutoRead || a.autoReadVisible != nil && !a.autoReadVisible() {
		return
	}

	select {
	case out <- request{kind: "autoRead", chat: current, anchor: anchor}:
		a.autoReadPending, a.lastAutoRead = true, target
	default:
	}
}
