package bslack

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// fakeSlack is a Slack Web API with one page of users and channels. With fail, it lists
// nothing; joinError is the error conversations.join answers with.
type fakeSlack struct {
	fail      bool
	joinError string
}

func (f fakeSlack) list(w http.ResponseWriter, body string) {
	if f.fail {
		_, _ = io.WriteString(w, `{"ok":false,"error":"internal_error"}`)
		return
	}

	_, _ = io.WriteString(w, body)
}

// start serves the fake and returns its API URL.
func (f fakeSlack) start(t *testing.T) string {
	t.Helper()

	mux := http.NewServeMux()
	mux.HandleFunc("/users.list", func(w http.ResponseWriter, _ *http.Request) {
		f.list(w, `{"ok":true,"members":[{"id":"U1","name":"alice"},{"id":"U2","name":"bob"}],`+
			`"response_metadata":{"next_cursor":""}}`)
	})
	mux.HandleFunc("/conversations.list", func(w http.ResponseWriter, _ *http.Request) {
		f.list(w, `{"ok":true,"channels":[{"id":"C1","name":"general"},{"id":"C2","name":"random"}],`+
			`"response_metadata":{"next_cursor":""}}`)
	})
	mux.HandleFunc("/conversations.join", func(w http.ResponseWriter, _ *http.Request) {
		if f.joinError != "" {
			_, _ = io.WriteString(w, `{"ok":false,"error":"`+f.joinError+`"}`)
			return
		}

		_, _ = io.WriteString(w, `{"ok":true,"channel":{"id":"C1","name":"general"}}`)
	})
	mux.HandleFunc("/rtm.connect", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"ok":false,"error":"invalid_auth"}`)
	})

	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	return server.URL + "/"
}

func newFakeSlack(t *testing.T) *slack.Client {
	t.Helper()

	return slack.New("xoxb-test", slack.OptionAPIURL(fakeSlack{}.start(t)))
}

func discardLog() *logrus.Entry {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	return logrus.NewEntry(logger)
}

func TestPopulateUsers(t *testing.T) {
	users := newUserManager(discardLog(), newFakeSlack(t))

	users.populateUsers(true)

	require.Len(t, users.users, 2)
	assert.Equal(t, "alice", users.users["U1"].Name)
	assert.Equal(t, "bob", users.users["U2"].Name)
	assert.False(t, users.refreshInProgress)
	assert.True(t, users.earliestRefresh.After(time.Now()), "the next refresh waits")

	users.users = nil
	users.populateUsers(false)
	assert.Nil(t, users.users, "a refresh right after another one is skipped")
}

func TestPopulateChannels(t *testing.T) {
	channels := newChannelManager(discardLog(), newFakeSlack(t))

	channels.populateChannels(true)

	require.Len(t, channels.channelsByID, 2)
	assert.Equal(t, testChannelName, channels.channelsByID["C1"].Name)
	assert.Equal(t, "C2", channels.channelsByName["random"].ID)
	assert.False(t, channels.refreshInProgress)
	assert.True(t, channels.earliestRefresh.After(time.Now()), "the next refresh waits")

	channels.channelsByID = nil
	channels.populateChannels(false)
	assert.Nil(t, channels.channelsByID, "a refresh right after another one is skipped")
}

// A failed refresh does not block the ones after it.
func TestPopulateAfterAnError(t *testing.T) {
	sc := slack.New("xoxb-test", slack.OptionAPIURL(fakeSlack{fail: true}.start(t)))

	users := newUserManager(discardLog(), sc)
	users.populateUsers(true)
	assert.False(t, users.refreshInProgress, "the user refresh is over")

	channels := newChannelManager(discardLog(), sc)
	channels.populateChannels(true)
	assert.False(t, channels.refreshInProgress, "the channel refresh is over")
}
