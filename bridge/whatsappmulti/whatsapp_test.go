package bwhatsapp

import (
	"maps"
	"slices"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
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

func TestImageExtension(t *testing.T) {
	assert.Equal(t, ".jpg", imageExtension(nil), "an unknown type is saved as .jpg")
	assert.Equal(t, ".jpg", imageExtension([]string{".jfif", ".jpg"}), ".jfif becomes .jpg")
	assert.Equal(t, ".jpg", imageExtension([]string{".jpe", ".jpg"}), ".jpe becomes .jpg")
	assert.Equal(t, ".png", imageExtension([]string{".png"}), "else the first one is used")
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

// logged runs handle on a bridge whose client has no session and returns its log.
func logged(t *testing.T, handle func(b *Bwhatsapp)) []string {
	t.Helper()

	b, remote := newTextTestBridge()
	logger, hook := test.NewNullLogger()
	logger.SetLevel(logrus.DebugLevel)
	b.Log = logrus.NewEntry(logger)

	require.NotPanics(t, func() { handle(b) })
	assert.Empty(t, remote, "nothing is relayed when the download fails")

	var messages []string

	for _, entry := range hook.AllEntries() {
		messages = append(messages, entry.Message)
	}

	return messages
}

func mediaEvent(content *waE2E.Message) *events.Message {
	var message events.Message

	message.Message = content
	message.Info = textInfo()

	return &message
}

func TestHandleImageMessageWithAnUnknownType(t *testing.T) {
	image := &waE2E.ImageMessage{Mimetype: new("image/x-unknown-to-mime")}

	messages := logged(t, func(b *Bwhatsapp) {
		b.handleImageMessage(mediaEvent(&waE2E.Message{ImageMessage: image}))
	})

	assert.Contains(t, messages, "Trying to download TEXT.jpg with type image/x-unknown-to-mime")
}

func TestHandleAudioMessageReportsAudio(t *testing.T) {
	audio := &waE2E.AudioMessage{Mimetype: new("audio/ogg")}

	messages := logged(t, func(b *Bwhatsapp) {
		b.handleAudioMessage(mediaEvent(&waE2E.Message{AudioMessage: audio}))
	})

	require.NotEmpty(t, messages)
	assert.Contains(t, messages[len(messages)-1], "Download audio failed")
}

// An empty file list is sent as text, like a message without files.
func TestSendWithAnEmptyFileList(t *testing.T) {
	b, _ := newReactionTestBridge()
	own := types.NewJID("111", types.DefaultUserServer)
	b.wc = whatsmeow.NewClient(&store.Device{ID: &own}, nil)

	var err error

	require.NotPanics(t, func() {
		_, err = b.Send(config.Message{Channel: "group@g.us", Text: "hi", Extra: map[string][]any{"file": {}}})
	})
	assert.NotErrorIs(t, err, errNotFileInfo, "it is not treated as a file")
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
