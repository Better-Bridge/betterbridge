package bwhatsapp

import (
	"maps"
	"slices"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

const (
	testSender  = "222"
	testMention = "333"
)

// newTextTestBridge returns a bridge that knows the sender and the mentioned user by name.
func newTextTestBridge() (*Bwhatsapp, chan config.Message) {
	b, remote := newReactionTestBridge()

	b.contacts = map[types.JID]types.ContactInfo{
		types.NewJID(testSender, types.DefaultUserServer):  {FullName: "Alice"},
		types.NewJID(testMention, types.DefaultUserServer): {FullName: "Bob"},
	}
	b.userAvatars = map[string]string{testSender + "@s.whatsapp.net": "https://avatar"}

	return b, remote
}

func textInfo() types.MessageInfo {
	var info types.MessageInfo

	info.Chat = types.NewJID("group", types.GroupServer)
	info.Sender = types.NewJID(testSender, types.DefaultUserServer)
	info.ID = "TEXT"

	return info
}

func TestHandleTextMessage(t *testing.T) {
	quoted, participant := "PARENT", testMention+"@s.whatsapp.net"

	tests := []struct {
		name     string
		msg      *waE2E.Message
		text     string
		parentID string
	}{
		{
			name: "a plain message",
			msg:  &waE2E.Message{Conversation: new("hello")},
			text: "hello",
		},
		{
			name: "a link preview has no context",
			msg:  &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{Text: new("see https://x")}},
			text: "see https://x",
		},
		{
			name: "a reply names mentioned users and its parent",
			msg: &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: new("hi @" + testMention),
				ContextInfo: &waE2E.ContextInfo{
					MentionedJID: []string{participant},
					StanzaID:     &quoted,
					Participant:  &participant,
				},
			}},
			text:     "hi @Bob",
			parentID: participant + "/PARENT",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, remote := newTextTestBridge()

			b.handleTextMessage(textInfo(), tt.msg)

			require.Len(t, remote, 1)

			got := <-remote
			assert.Equal(t, tt.text, got.Text)
			assert.Equal(t, tt.parentID, got.ParentID)
			assert.Equal(t, "Alice", got.Username)
			assert.Equal(t, testSender+"@s.whatsapp.net", got.UserID)
			assert.Equal(t, testSender+"@s.whatsapp.net/TEXT", got.ID)
			assert.Equal(t, "group@g.us", got.Channel)
			assert.Equal(t, "https://avatar", got.Avatar)
		})
	}
}

func TestHandleTextMessageWithoutText(t *testing.T) {
	b, remote := newTextTestBridge()

	b.handleTextMessage(textInfo(), &waE2E.Message{Conversation: new("")})

	assert.Empty(t, remote, "a message without text is not relayed")
}

func TestHandleTextMessageTakesTheSenderFromTheContext(t *testing.T) {
	b, remote := newTextTestBridge()
	participant := testMention
	b.contacts[types.JID{}] = types.ContactInfo{FullName: "Unknown"}

	info := textInfo()
	info.Sender = types.JID{}

	b.handleTextMessage(info, &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text:        new("hi"),
		ContextInfo: &waE2E.ContextInfo{Participant: &participant},
	}})

	require.Len(t, remote, 1)
	assert.Equal(t, testMention+"@s.whatsapp.net", (<-remote).UserID)
}

func TestVideoExtension(t *testing.T) {
	assert.Equal(t, ".mp4", videoExtension(nil), "an unknown type is saved as .mp4")
	assert.Equal(t, ".mp4", videoExtension([]string{".f4v", ".mp4"}), ".mp4 is preferred")
	assert.Equal(t, ".3gp", videoExtension([]string{".3gp", ".3gpp"}), "else the first one is used")
}

func TestMapUsers(t *testing.T) {
	b, _ := newTextTestBridge()
	b.users = make(map[string]types.ContactInfo)
	b.contacts[types.NewJID("group", types.GroupServer)] = types.ContactInfo{FullName: "Group"}
	b.contacts[types.NewJID("status", types.BroadcastServer)] = types.ContactInfo{FullName: "Status"}

	b.mapUsers()

	assert.ElementsMatch(t, []string{testSender + "@s.whatsapp.net", testMention + "@s.whatsapp.net"},
		slices.Collect(maps.Keys(b.users)), "groups and the status broadcast are not users")
}

// Send's paths that end before anything reaches WhatsApp.
func TestSendWithoutWhatsApp(t *testing.T) {
	tests := []struct {
		name string
		msg  config.Message
		err  error
	}{
		{
			name: "a reaction to an unknown message ID",
			msg:  config.Message{Event: config.EventReactionAdd, ID: "bad", Text: "👍"},
			err:  errBadMessageID,
		},
		{
			name: "a delete of a message from before the bridge started",
			msg:  config.Message{Event: config.EventMsgDelete},
		},
		{
			name: "a file that is not a FileInfo",
			msg:  config.Message{Extra: map[string][]any{"file": {"not a file"}}},
			err:  errNotFileInfo,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _ := newReactionTestBridge()

			id, err := b.Send(tt.msg)

			assert.ErrorIs(t, err, tt.err)
			assert.Empty(t, id)
		})
	}
}
