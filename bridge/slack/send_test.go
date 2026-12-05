package bslack

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/matterhook"
	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testAccount is the account messages from the gateway come from.
const testAccount = "irc.test"

// fakeWebhook records the messages posted to it.
type fakeWebhook struct {
	sync.Mutex

	status   int
	messages []matterhook.OMessage
}

func (f *fakeWebhook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var msg matterhook.OMessage

	if json.NewDecoder(r.Body).Decode(&msg) == nil {
		f.Lock()
		f.messages = append(f.messages, msg)
		f.Unlock()
	}

	w.WriteHeader(f.status)
}

func newWebhookBridge(t *testing.T, settings string, status int) (*Bslack, *fakeWebhook) {
	t.Helper()

	hook := &fakeWebhook{status: status}
	server := httptest.NewServer(hook)
	t.Cleanup(server.Close)

	b := newConfiguredBridge(settings)
	b.mh = matterhook.New(server.URL, matterhook.Config{DisableServer: true})

	return b, hook
}

func TestSendWebhook(t *testing.T) {
	b, hook := newWebhookBridge(t, "PrefixMessagesWithNick=true\n", http.StatusOK)
	attachments := []slack.Attachment{{Text: attachedText}}

	err := b.sendWebhook(config.Message{
		Account:  testAccount,
		Channel:  testChannelName,
		Username: "alice: ",
		Text:     "hello",
		Avatar:   "https://avatar",
		Extra: map[string][]any{
			"file":           {config.FileInfo{URL: "https://file"}, "not a file"},
			sSlackAttachment: {attachments},
		},
	})
	require.NoError(t, err)

	require.Len(t, hook.messages, 1)

	got := hook.messages[0]
	assert.Equal(t, "alice: hello https://file", got.Text, "the nick and file URLs are added")
	assert.Equal(t, testChannelName, got.Channel)
	assert.Equal(t, "alice: ", got.UserName)
	assert.Equal(t, "https://avatar", got.IconURL, "the avatar is the icon")
	assert.Equal(t, attachments, got.Attachments)
}

func TestSendWebhookSkipsEvents(t *testing.T) {
	b, hook := newWebhookBridge(t, "", http.StatusOK)

	require.NoError(t, b.sendWebhook(config.Message{Event: config.EventJoin, Text: "joined"}))
	assert.Empty(t, hook.messages)
}

func TestSendWebhookReportsFailures(t *testing.T) {
	b, _ := newWebhookBridge(t, "", http.StatusInternalServerError)

	assert.Error(t, b.sendWebhook(config.Message{Account: testAccount, Text: "hello"}))
}
