package bxmpp

import (
	"io"
	"testing"
	"time"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/xmppo/go-xmpp"
)

const (
	testBotNick = "bridgebot"
	testRemote  = "room@muc.example.org/alice"
	testMedia   = "https://media.example.org"
	testText    = "hello"
	formTypeVar = "FORM_TYPE"
	maxSizeVar  = "max-file-size"
	uploadNS    = "urn:xmpp:http:upload:0"
)

// newChatTestBridge returns a bridge that already knows testRemote's avatar, so handling a
// chat message does not need an XMPP connection.
func newChatTestBridge() (*Bxmpp, chan config.Message) {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var br bridge.Bridge

	br.Account, br.Log = "xmpp.test", logrus.NewEntry(logger)
	br.Config = config.NewConfigFromString(logger, []byte("[xmpp.test]\nNick=\""+testBotNick+"\"\n"))
	br.General = &config.Protocol{MediaServerDownload: testMedia}

	remote := make(chan config.Message, 1)

	b, _ := New(&bridge.Config{Bridge: &br, Remote: remote}).(*Bxmpp)
	b.startTime = time.Now().Add(-time.Minute)
	b.avatarAvailability[testRemote] = true
	b.avatarMap[testRemote] = "hash"

	return b, remote
}

func groupchat(text string) xmpp.Chat {
	return xmpp.Chat{Type: groupchatType, Remote: testRemote, Text: text, StanzaID: xmpp.StanzaID{ID: "stanza1"}}
}

func TestHandleChatSendsGroupchatMessages(t *testing.T) {
	cases := []struct {
		text      string
		wantText  string
		wantEvent string
	}{
		{testText, testText, ""},
		{"/me waves", "waves", config.EventUserAction},
		{"alice has set the subject to: news", "alice has set the subject to: news", config.EventTopicChange},
	}

	for _, c := range cases {
		b, remote := newChatTestBridge()

		b.handleChat(groupchat(c.text))

		select {
		case msg := <-remote:
			assert.Equal(t, c.wantText, msg.Text, c.text)
			assert.Equal(t, c.wantEvent, msg.Event, c.text)
			assert.Equal(t, "alice", msg.Username, c.text)
			assert.Equal(t, "room", msg.Channel, c.text)
			assert.Equal(t, testRemote, msg.UserID, c.text)
			assert.Equal(t, "stanza1", msg.ID, c.text)
			assert.Equal(t, testMedia+"/hash/room_muc_example_org_alice.png", msg.Avatar, c.text)
		default:
			t.Errorf("%s: no message sent to the gateway", c.text)
		}
	}
}

func TestHandleChatSkipsOtherMessages(t *testing.T) {
	own := groupchat(testText)
	own.Remote = "room@muc.example.org/" + testBotNick

	cases := []struct {
		name string
		chat xmpp.Chat
	}{
		{"server error", xmpp.Chat{Type: "error", Remote: testRemote, Text: testText}},
		{"direct message", xmpp.Chat{Type: "chat", Remote: testRemote, Text: testText}},
		{"own message", own},
		{"empty message", groupchat("")},
	}

	for _, c := range cases {
		b, remote := newChatTestBridge()

		b.handleChat(c.chat)
		assert.Empty(t, remote, c.name)
	}
}

func TestAvatarURLIsEmptyUntilTheAvatarIsAvailable(t *testing.T) {
	b, _ := newChatTestBridge()
	b.avatarAvailability[testRemote] = false

	assert.Empty(t, b.avatarURL(testRemote))

	b.avatarAvailability[testRemote] = true
	assert.NotEmpty(t, b.avatarURL(testRemote))
}

func TestHandleDiscoResultRecordsOnlyFileStores(t *testing.T) {
	sizeForm := []xmpp.DiscoX{{Field: []xmpp.DiscoXField{
		{Var: formTypeVar, Value: []string{uploadNS}},
		{Var: maxSizeVar, Value: []string{"1024"}},
	}}}

	b, _ := newChatTestBridge()

	b.handleDiscoResult(xmpp.DiscoResult{
		From:       "proxy.example.org",
		Identities: []xmpp.DiscoIdentity{{Category: "proxy", Type: "bytestreams"}},
		X:          sizeForm,
	})
	assert.Empty(t, b.httpUploadComponent, "other components are ignored")

	b.handleDiscoResult(xmpp.DiscoResult{
		From:       "upload.example.org",
		Identities: []xmpp.DiscoIdentity{{Category: "store", Type: "file"}},
		X:          sizeForm,
	})
	assert.Equal(t, "upload.example.org", b.httpUploadComponent)
	assert.Equal(t, int64(1024), b.httpUploadMaxSize)
}

func TestExtractMaxSizeFromXToleratesFieldsWithoutValues(t *testing.T) {
	uploadType := xmpp.DiscoXField{Var: formTypeVar, Value: []string{uploadNS}}
	size := xmpp.DiscoXField{Var: maxSizeVar, Value: []string{"1024"}}

	cases := []struct {
		name   string
		fields []xmpp.DiscoXField
		want   int64
	}{
		{"upload form", []xmpp.DiscoXField{uploadType, size}, 1024},
		{"other form", []xmpp.DiscoXField{{Var: formTypeVar, Value: []string{"urn:example:other"}}, size}, 0},
		{"max-file-size first", []xmpp.DiscoXField{size}, 0},
		{"previous field without a value", []xmpp.DiscoXField{{Var: formTypeVar}, size}, 0},
		{"max-file-size without a value", []xmpp.DiscoXField{uploadType, {Var: maxSizeVar}}, 0},
	}

	for _, c := range cases {
		b, _ := newChatTestBridge()

		assert.NotPanics(t, func() {
			assert.Equal(t, c.want, b.extractMaxSizeFromX(&[]xmpp.DiscoX{{Field: c.fields}}), c.name)
		}, c.name)
	}
}
