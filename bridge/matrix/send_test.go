package bmatrix

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	mautrix "maunium.net/go/mautrix"
	"maunium.net/go/mautrix/event"
)

const (
	testChannel     = "general"
	testSentID      = "$sent"
	testLoginToken  = "new-session-token"
	testLoginDevice = "LOGINDEV"
	testEditedID    = "$old"
	testParentID    = "$parent"
	testSendUser    = "alice: "
	testSendText    = "hello"
	keyBody         = "body"
	keyFormatted    = "formatted_body"
	keyMsgType      = "msgtype"
	keyRelatesTo    = "m.relates_to"
	keyNewContent   = "m.new_content"
	keyPerMsgProf   = "com.beeper.per_message_profile"
	pathSendMsg     = "/send/m.room.message/"
	pathRoomMember  = "/state/m.room.member/"
)

type sentRequest struct {
	path string
	body map[string]any
}

// fakeHomeserver records every request the client makes and answers each with testSentID.
type fakeHomeserver struct {
	sync.Mutex

	requests []sentRequest
}

func (f *fakeHomeserver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any

	_ = json.NewDecoder(r.Body).Decode(&body)

	f.Lock()
	f.requests = append(f.requests, sentRequest{path: r.URL.Path, body: body})
	f.Unlock()

	switch {
	case strings.HasSuffix(r.URL.Path, "/sync"):
		w.WriteHeader(http.StatusInternalServerError)
	case strings.HasSuffix(r.URL.Path, "/login"):
		_, _ = io.WriteString(w, `{"user_id":"`+testBot.String()+`","access_token":"`+testLoginToken+`","device_id":"`+testLoginDevice+`"}`)
	default:
		_, _ = io.WriteString(w, `{"event_id":"`+testSentID+`"}`)
	}
}

// newSendTestBridge returns a bridge whose client talks to a fake homeserver. "{SERVER}"
// in settings is replaced with the fake homeserver's URL.
func newSendTestBridge(t *testing.T, settings string) (*Bmatrix, *fakeHomeserver) {
	t.Helper()

	hs := &fakeHomeserver{}
	server := httptest.NewServer(hs)
	t.Cleanup(server.Close)

	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var br bridge.Bridge

	settings = strings.ReplaceAll(settings, "{SERVER}", server.URL)
	br.Account, br.Log = "matrix.test", logrus.NewEntry(logger)
	br.Config = config.NewConfigFromString(logger, []byte("[matrix.test]\n"+settings))
	br.General = &config.Protocol{}

	b, _ := New(&bridge.Config{Bridge: &br}).(*Bmatrix)
	b.UserID = testBot
	b.RoomMap[testRoom] = testChannel

	var err error

	b.mc, err = mautrix.NewClient(server.URL, testBot, "token")
	require.NoError(t, err)

	return b, hs
}

func newSendMessage() config.Message {
	return config.Message{Username: testSendUser, Text: testSendText, Channel: testChannel, Account: "irc.test"}
}

// lastRequest returns the only message request sent, failing the test if there is not exactly one.
func lastRequest(t *testing.T, hs *fakeHomeserver, pathPart string) map[string]any {
	t.Helper()

	var found []sentRequest

	for _, r := range hs.requests {
		if strings.Contains(r.path, pathPart) {
			found = append(found, r)
		}
	}

	require.Len(t, found, 1, "requests to %s", pathPart)

	return found[0].body
}

func TestSendEventsUseTheMatchingMessageType(t *testing.T) {
	cases := []struct {
		event   string
		msgType event.MessageType
	}{
		{"", event.MsgText},
		{config.EventUserAction, event.MsgEmote},
		{config.EventJoin, event.MsgNotice},
		{config.EventLeave, event.MsgNotice},
		{config.EventJoinLeave, event.MsgNotice},
	}

	for _, c := range cases {
		b, hs := newSendTestBridge(t, "")
		msg := newSendMessage()
		msg.Event = c.event

		id, err := b.Send(msg)

		require.NoError(t, err, c.event)
		assert.Equal(t, testSentID, id, c.event)

		body := lastRequest(t, hs, pathSendMsg)
		assert.Equal(t, string(c.msgType), body[keyMsgType], c.event)
		assert.Equal(t, testSendUser+testSendText, body[keyBody], c.event)
		assert.Equal(t, string(event.FormatHTML), body["format"], c.event)
	}
}

func TestSendDeleteRedactsOnlyWithAnID(t *testing.T) {
	b, hs := newSendTestBridge(t, "")
	msg := newSendMessage()
	msg.Event = config.EventMsgDelete

	id, err := b.Send(msg)
	require.NoError(t, err)
	assert.Empty(t, id)
	assert.Empty(t, hs.requests, "nothing is redacted without an ID")

	msg.ID = testEditedID

	id, err = b.Send(msg)
	require.NoError(t, err)
	assert.Equal(t, testSentID, id)
	lastRequest(t, hs, "/redact/"+testEditedID+"/")
}

func TestSendEditReplacesTheOriginal(t *testing.T) {
	b, hs := newSendTestBridge(t, "")
	msg := newSendMessage()
	msg.ID = testEditedID

	id, err := b.Send(msg)

	require.NoError(t, err)
	assert.Equal(t, testEditedID, id, "an edit keeps the original ID")

	body := lastRequest(t, hs, pathSendMsg)
	assert.Equal(t, "* "+testSendUser+testSendText, body[keyBody])
	assert.Equal(t, map[string]any{"rel_type": "m.replace", "event_id": testEditedID}, body[keyRelatesTo])

	newContent, _ := body[keyNewContent].(map[string]any)
	assert.Equal(t, testSendUser+testSendText, newContent[keyBody])
}

func TestSendReplyPointsAtTheParent(t *testing.T) {
	b, hs := newSendTestBridge(t, "")
	msg := newSendMessage()
	msg.ParentID = testParentID

	id, err := b.Send(msg)

	require.NoError(t, err)
	assert.Equal(t, testSentID, id)

	relatesTo, _ := lastRequest(t, hs, pathSendMsg)[keyRelatesTo].(map[string]any)
	assert.Equal(t, map[string]any{"event_id": testParentID}, relatesTo["m.in_reply_to"])
}

func TestSendHTMLDisableDropsFormattedBodies(t *testing.T) {
	cases := []struct {
		name string
		edit func(*config.Message)
	}{
		{"action", func(m *config.Message) { m.Event = config.EventUserAction }},
		{"edit", func(m *config.Message) { m.ID = testEditedID }},
		{"notice", func(m *config.Message) { m.Event = config.EventJoin }},
		{"reply", func(m *config.Message) { m.ParentID = testParentID }},
	}

	for _, c := range cases {
		b, hs := newSendTestBridge(t, "HTMLDisable=true\n")
		msg := newSendMessage()
		c.edit(&msg)

		_, err := b.Send(msg)
		require.NoError(t, err, c.name)

		body := lastRequest(t, hs, pathSendMsg)
		assert.NotContains(t, body, keyFormatted, c.name)
		assert.NotContains(t, body, "format", c.name)

		if newContent, ok := body[keyNewContent].(map[string]any); ok {
			assert.NotContains(t, newContent, keyFormatted, c.name)
		}
	}
}

func TestSendMSC4144AddsTheProfileExceptToNotices(t *testing.T) {
	cases := []struct {
		name        string
		edit        func(*config.Message)
		wantProfile bool
	}{
		{"action", func(m *config.Message) { m.Event = config.EventUserAction }, true},
		{"edit", func(m *config.Message) { m.ID = testEditedID }, true},
		{"reply", func(m *config.Message) { m.ParentID = testParentID }, true},
		{"notice", func(m *config.Message) { m.Event = config.EventJoin }, false},
	}

	for _, c := range cases {
		b, hs := newSendTestBridge(t, "UseMSC4144=true\n")
		msg := newSendMessage()
		c.edit(&msg)

		_, err := b.Send(msg)
		require.NoError(t, err, c.name)

		body := lastRequest(t, hs, pathSendMsg)
		if !c.wantProfile {
			assert.NotContains(t, body, keyPerMsgProf, c.name)
			continue
		}

		profile, _ := body[keyPerMsgProf].(map[string]any)
		assert.Equal(t, testSendUser, profile["displayname"], c.name)

		text := body
		if newContent, ok := body[keyNewContent].(map[string]any); ok {
			text = newContent

			assert.Contains(t, newContent, keyPerMsgProf, c.name)
		}

		assert.Equal(t, testSendUser+": "+testSendText, text[keyBody], c.name)
		formatted, _ := text[keyFormatted].(string)
		assert.True(t, strings.HasPrefix(formatted, "<strong data-mx-profile-fallback>"), c.name)
	}
}

func TestSendSpoofUsernameSendsTheTextAlone(t *testing.T) {
	b, hs := newSendTestBridge(t, "SpoofUsername=true\n")

	_, err := b.Send(newSendMessage())
	require.NoError(t, err)

	member := lastRequest(t, hs, pathRoomMember)
	assert.Equal(t, testSendUser, member["displayname"])
	assert.Equal(t, testSendText, lastRequest(t, hs, pathSendMsg)[keyBody])
}
