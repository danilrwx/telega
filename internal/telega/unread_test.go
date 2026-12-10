package telega

import (
	"context"
	"testing"

	"github.com/gotd/td/bin"
	"github.com/gotd/td/telegram"
	"github.com/gotd/td/tg"
)

func TestMentionBadgeFollowsReadsOnAnotherDevice(t *testing.T) {
	channel := peerKey{'c', 8}
	group := peerKey{'g', 9}
	a := app{chats: []chat{
		{key: channel, input: &tg.InputPeerChannel{ChannelID: channel.id}, unread: unreadState{count: 2, mentions: 1, topID: 10}},
		{key: group, input: &tg.InputPeerChat{ChatID: group.id}, unread: unreadState{mentions: 1}},
	}}

	syncMentions := func(want tg.InputPeerClass, dialog *tg.Dialog) {
		t.Helper()

		req := a.mentionRequest()
		if len(req.mentionPeers) != 1 {
			t.Fatalf("got %d dialogs to refresh, want one", len(req.mentionPeers))
		}

		api := tg.NewClient(telegram.InvokeFunc(func(_ context.Context, input bin.Encoder, output bin.Decoder) error {
			peer := input.(*tg.MessagesGetPeerDialogsRequest).Peers[0].(*tg.InputDialogPeer).Peer
			if peer.TypeID() != want.TypeID() {
				t.Fatalf("requested dialog %v, want %v", peer, want)
			}

			*output.(*tg.MessagesPeerDialogs) = tg.MessagesPeerDialogs{Dialogs: []tg.DialogClass{dialog}}

			return nil
		}))

		clear(a.mentionRefresh)
		a.receive(nil, serverEvent{kind: req.kind, chats: fetchMentionCounts(t.Context(), api, req.mentionPeers)})
	}

	a.receive(nil, serverEvent{kind: "read", chat: channel, unread: unreadState{inboxID: 10}})
	syncMentions(a.chats[0].input, &tg.Dialog{
		Peer: &tg.PeerChannel{ChannelID: channel.id}, TopMessage: 10, ReadInboxMaxID: 10, UnreadMentionsCount: 1,
	})

	if badge := a.chats[0].unread.badge(); badge != "@" {
		t.Fatalf("badge with an unread mention = %q, want @", badge)
	}

	events := make(chan serverEvent, 1)
	dispatch := tg.NewUpdateDispatcher()
	registerReadContentsUpdates(dispatch, events)

	for _, update := range []struct {
		raw    tg.UpdateClass
		index  int
		dialog *tg.Dialog
	}{
		{
			raw: &tg.UpdateChannelReadMessagesContents{ChannelID: channel.id, Messages: []int{9}},
			dialog: &tg.Dialog{
				Peer: &tg.PeerChannel{ChannelID: channel.id}, TopMessage: 10, ReadInboxMaxID: 10,
			},
		},
		{
			raw:    &tg.UpdateReadMessagesContents{Messages: []int{11}},
			index:  1,
			dialog: &tg.Dialog{Peer: &tg.PeerChat{ChatID: group.id}},
		},
	} {
		if err := dispatch.Handle(t.Context(), &tg.UpdateShort{Update: update.raw}); err != nil {
			t.Fatal(err)
		}

		select {
		case e := <-events:
			a.receive(nil, e)
		default:
			t.Fatalf("no event dispatched for %T", update.raw)
		}

		syncMentions(a.chats[update.index].input, update.dialog)

		if badge := a.chats[update.index].unread.badge(); badge != "" {
			t.Fatalf("badge after reading mentions = %q, want empty", badge)
		}
	}
}

func TestMentionRefreshDoesNotDoubleCountLiveMessage(t *testing.T) {
	peer := peerKey{'c', 8}
	a := app{chats: []chat{{key: peer, unread: unreadState{topID: 10}}}}
	a.receive(nil, serverEvent{kind: "refreshMentions", chats: []chat{
		{key: peer, unread: unreadState{topID: 11, mentions: 1}},
	}})
	a.receive(nil, serverEvent{kind: "new", chat: peer, log: []message{{id: 11, mentioned: true}}})
	a.receive(nil, serverEvent{kind: "refreshMentions", chats: []chat{
		{key: peer, unread: unreadState{topID: 10}},
	}})

	if badge := a.chats[0].unread.badge(); badge != "1@" {
		t.Fatalf("badge after overlapping updates = %q, want 1@", badge)
	}
}
