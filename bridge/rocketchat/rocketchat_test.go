package brocketchat

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/matterhook"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testRoomID      = "room1"
	testRoomName    = "general"
	testHashChannel = "#" + testRoomName
	testAccount     = "irc.test"
)

func newSendTestBridge(settings string) *Brocketchat {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var br bridge.Bridge

	br.Account, br.Log = "rocketchat.test", logrus.NewEntry(logger)
	br.Config = config.NewConfigFromString(logger, []byte("[rocketchat.test]\n"+settings))
	br.General = &config.Protocol{}

	return &Brocketchat{
		Config:     &bridge.Config{Bridge: &br},
		channelMap: map[string]string{testRoomID: testRoomName},
	}
}

func TestSendIgnoresDeleteWithoutID(t *testing.T) {
	b := newSendTestBridge("")

	id, err := b.Send(config.Message{Event: config.EventMsgDelete, Channel: testHashChannel})

	require.NoError(t, err)
	assert.Empty(t, id)
}

func TestSendUsesWebhookWhenConfigured(t *testing.T) {
	var got []matterhook.OMessage

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m matterhook.OMessage

		assert.NoError(t, json.NewDecoder(r.Body).Decode(&m))

		got = append(got, m)
	}))
	defer server.Close()

	b := newSendTestBridge("WebhookURL=\"" + server.URL + "\"\n")
	b.mh = matterhook.New(server.URL, matterhook.Config{DisableServer: true})

	id, err := b.Send(config.Message{Text: "hello", Username: "alice", Channel: testHashChannel, Account: testAccount})

	require.NoError(t, err)
	assert.Empty(t, id)

	if assert.Len(t, got, 1) {
		assert.Equal(t, "hello", got[0].Text)
		assert.Equal(t, "alice", got[0].UserName)
		assert.Equal(t, testRoomName, got[0].Channel, "the leading # is stripped")
	}
}

func TestExtraMessagesReportsOversizedFiles(t *testing.T) {
	b := newSendTestBridge("")
	msg := config.Message{
		Channel: testHashChannel,
		Account: testAccount,
		Extra: map[string][]any{
			config.EventFileFailureSize: {config.FileInfo{Name: "big.png", Size: 42}},
		},
	}

	smsgs := b.extraMessages(&msg)

	if assert.Len(t, smsgs, 1) {
		assert.Equal(t, testRoomID, smsgs[0].RoomID)
		assert.Contains(t, smsgs[0].Msg, "big.png")
		assert.Equal(t, "<system> ", smsgs[0].Alias)
	}

	assert.Empty(t, b.extraMessages(&config.Message{Channel: testRoomName, Extra: map[string][]any{}}))
}
