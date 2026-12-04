package bmattermost

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/matterhook"
	"github.com/matterbridge/matterclient"
	"github.com/mattermost/mattermost/server/public/model"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testTeam     = "team1"
	testSentPost = "sent1"
	testRootPost = "root1"
	testSender   = "alice: "
	testMessage  = "hello"
	testAuthor   = "alice"
	testNickname = "Ann"
	keyTeamID    = "team_id"
	keyMessage   = "message"
	keyRootID    = "root_id"
	pathPosts    = "/api/v4/posts"
)

type mattermostRequest struct {
	method string
	path   string
	body   map[string]any
}

// fakeMattermost records REST requests. Created posts get testSentPost, and every post
// it is asked for has root testRootPost.
type fakeMattermost struct {
	sync.Mutex

	requests []mattermostRequest
}

func (f *fakeMattermost) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any

	_ = json.NewDecoder(r.Body).Decode(&body)

	f.Lock()
	f.requests = append(f.requests, mattermostRequest{method: r.Method, path: r.URL.Path, body: body})
	f.Unlock()

	w.Header().Set("Content-Type", "application/json")

	id := strings.TrimPrefix(r.URL.Path, pathPosts+"/")

	var reply map[string]string

	switch {
	case r.Method == http.MethodPost && r.URL.Path == pathPosts:
		reply = map[string]string{"id": testSentPost}
	case r.Method == http.MethodGet:
		reply = map[string]string{"id": id, keyRootID: testRootPost}
	case r.Method == http.MethodDelete:
		reply = map[string]string{"status": "OK"}
	default:
		reply = map[string]string{"id": id}
	}

	err := json.NewEncoder(w).Encode(reply)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

func (f *fakeMattermost) matching(method, path string) []mattermostRequest {
	f.Lock()
	defer f.Unlock()

	var found []mattermostRequest

	for _, r := range f.requests {
		if r.method == method && r.path == path {
			found = append(found, r)
		}
	}

	return found
}

// newSendTestBridge returns a bridge whose client talks to a fake Mattermost API, with the
// bot user "bot" in team testTeam. "{SERVER}" in settings is replaced with its URL.
func newSendTestBridge(t *testing.T, settings string) (*Bmattermost, *fakeMattermost, chan config.Message) {
	t.Helper()

	fake := &fakeMattermost{}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var br bridge.Bridge

	br.Account, br.Log = "mattermost.test", logrus.NewEntry(logger)
	br.Config = config.NewConfigFromString(logger,
		[]byte("[mattermost.test]\n"+strings.ReplaceAll(settings, "{SERVER}", server.URL)))
	br.General = &config.Protocol{}

	remote := make(chan config.Message, 10)

	b, _ := New(&bridge.Config{Bridge: &br, Remote: remote}).(*Bmattermost)
	b.TeamID = testTeam
	b.mc = &matterclient.Client{
		Client:      model.NewAPIv4Client(server.URL),
		User:        &model.User{Id: testBotID, Username: "bot"},
		Users:       map[string]*model.User{testUserID: {Id: testUserID, Username: testAuthor, Nickname: testNickname}},
		MessageChan: make(chan *matterclient.Message, 10),
	}

	return b, fake, remote
}

func outgoing() config.Message {
	return config.Message{Username: testSender, Text: testMessage, Channel: "ID:" + testChannel, Account: "irc.test"}
}

func TestSendPostsMessagesActionsAndReplies(t *testing.T) {
	cases := []struct {
		name     string
		settings string
		edit     func(*config.Message)
		wantText string
		wantRoot string
	}{
		{"plain", "", func(*config.Message) {}, testMessage, ""},
		{"PrefixMessagesWithNick", "PrefixMessagesWithNick=true\n", func(*config.Message) {}, testSender + testMessage, ""},
		{"action", "", func(m *config.Message) { m.Event = config.EventUserAction }, "*" + testMessage + "*", ""},
		{"reply is posted to the thread root", "", func(m *config.Message) { m.ParentID = "reply1" },
			testMessage, testRootPost},
		{"parent not found", "", func(m *config.Message) { m.ParentID = config.ParentIDNotFound },
			"[thread]: " + testMessage, ""},
	}

	for _, c := range cases {
		b, fake, _ := newSendTestBridge(t, c.settings)
		msg := outgoing()
		c.edit(&msg)

		id, err := b.Send(msg)
		require.NoError(t, err, c.name)
		assert.Equal(t, testSentPost, id, c.name)

		posts := fake.matching(http.MethodPost, pathPosts)
		if assert.Len(t, posts, 1, c.name) {
			assert.Equal(t, c.wantText, posts[0].body[keyMessage], c.name)
			assert.Equal(t, testChannel, posts[0].body["channel_id"], c.name)

			root, _ := posts[0].body[keyRootID].(string)
			assert.Equal(t, c.wantRoot, root, c.name)
		}
	}
}

func TestSendEditsAndDeletes(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")
	msg := outgoing()
	msg.ID = "old1"

	id, err := b.Send(msg)
	require.NoError(t, err)
	assert.Equal(t, "old1", id)
	assert.Len(t, fake.matching(http.MethodPut, pathPosts+"/old1"), 1)

	msg.Event = config.EventMsgDelete

	id, err = b.Send(msg)
	require.NoError(t, err)
	assert.Equal(t, "old1", id)
	assert.Len(t, fake.matching(http.MethodDelete, pathPosts+"/old1"), 1)

	msg.ID = ""

	id, err = b.Send(msg)
	require.NoError(t, err)
	assert.Empty(t, id)
	assert.Len(t, fake.matching(http.MethodDelete, pathPosts+"/"), 0)
}

func TestSendNoticesExtraBeforeTheMessage(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")
	msg := outgoing()
	msg.Extra = map[string][]any{config.EventFileFailureSize: {config.FileInfo{Name: "big.png"}}}

	_, err := b.Send(msg)
	require.NoError(t, err)

	posts := fake.matching(http.MethodPost, pathPosts)
	if assert.Len(t, posts, 2) {
		assert.Contains(t, posts[0].body[keyMessage], "big.png")
		assert.Equal(t, testMessage, posts[1].body[keyMessage])
	}
}

func TestSendSkipsWhatItCannotSend(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")
	b.Account = mattermostPlugin

	id, err := b.Send(outgoing())
	require.NoError(t, err)
	assert.Empty(t, id)

	b, fake2, _ := newSendTestBridge(t, "")
	b.mc = nil

	reaction := outgoing()
	reaction.Event, reaction.ID = config.EventReactionAdd, "p1"

	id, err = b.Send(reaction)
	require.NoError(t, err, "webhooks can't react")
	assert.Empty(t, id)

	assert.Empty(t, fake.requests)
	assert.Empty(t, fake2.requests)
}

func TestSendUsesTheWebhookWhenConfigured(t *testing.T) {
	var got []matterhook.OMessage

	hook := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var m matterhook.OMessage

		assert.NoError(t, json.NewDecoder(r.Body).Decode(&m))

		got = append(got, m)
	}))
	defer hook.Close()

	b, fake, _ := newSendTestBridge(t, "WebhookURL=\""+hook.URL+"\"\n")
	b.mh = matterhook.New(hook.URL, matterhook.Config{DisableServer: true})

	_, err := b.Send(outgoing())
	require.NoError(t, err)
	assert.Len(t, got, 1)
	assert.Empty(t, fake.requests, "the API is not used")
}

func TestConnectNeedsAConnectionMethod(t *testing.T) {
	b, _, _ := newSendTestBridge(t, "Server=\"127.0.0.1:1\"\nNoTLS=true\n")
	require.ErrorIs(t, b.Connect(), errNoConnectionMethod)

	b, _, _ = newSendTestBridge(t, "")
	b.Account = mattermostPlugin
	require.NoError(t, b.Connect(), "the plugin account needs no connection")
}

// Connecting starts goroutines that outlive a test, so this checks which method each
// setting selects without running it.
func TestConnectMethodPreference(t *testing.T) {
	b, _, _ := newSendTestBridge(t, "")
	assert.Nil(t, b.connectMethod(), "no connection method")

	b, _, _ = newSendTestBridge(t, "WebhookBindAddress=\"127.0.0.1:0\"\nWebhookURL=\"http://hook\"\nToken=\"t\"\n")
	assert.Equal(t, reflect.ValueOf(b.doConnectWebhookBind).Pointer(), reflect.ValueOf(b.connectMethod()).Pointer(),
		"WebhookBindAddress comes first")

	b, _, _ = newSendTestBridge(t, "WebhookURL=\"http://hook\"\nToken=\"t\"\nLogin=\"l\"\n")
	assert.Equal(t, reflect.ValueOf(b.doConnectWebhookURL).Pointer(), reflect.ValueOf(b.connectMethod()).Pointer(),
		"WebhookURL comes before API logins")

	for _, settings := range []string{"Token=\"t\"\n", "Login=\"l\"\nPassword=\"p\"\n"} {
		b, _, _ = newSendTestBridge(t, settings)
		assert.NotNil(t, b.connectMethod(), settings)
	}
}

// newPostedMessage returns a websocket "posted" event for a post by testUserID in testChannel.
func newPostedMessage(eventType model.WebsocketEventType, text string) *matterclient.Message {
	post := &model.Post{Id: "p1", ChannelId: testChannel, Message: text, UserId: testUserID, RootId: "r1"}

	raw := model.NewWebSocketEvent(eventType, testTeam, testChannel, "", nil, "")
	raw = raw.SetData(map[string]any{keyTeamID: testTeam})

	return &matterclient.Message{
		Raw:      raw,
		Post:     post,
		Text:     text,
		Type:     post.Type,
		Username: testAuthor,
		UserID:   testUserID,
		Channel:  "town-square",
		Team:     testTeam,
	}
}

// receiveAll runs handleMatterClient over msgs and returns what it passed on.
func receiveAll(b *Bmattermost, msgs ...*matterclient.Message) []*config.Message {
	for _, m := range msgs {
		b.mc.MessageChan <- m
	}

	close(b.mc.MessageChan)

	out := make(chan *config.Message, len(msgs))
	b.handleMatterClient(out)
	close(out)

	var got []*config.Message
	for m := range out {
		got = append(got, m)
	}

	return got
}

func TestHandleMatterClientForwardsPostsEditsAndDeletes(t *testing.T) {
	cases := []struct {
		name      string
		settings  string
		eventType model.WebsocketEventType
		wantText  string
		wantEvent string
		wantUser  string
	}{
		{"posted", "", model.WebsocketEventPosted, testMessage, "", testNickname},
		{"UseUsername", "UseUsername=true\n", model.WebsocketEventPosted, testMessage, "", testAuthor},
		{"edited", "EditSuffix=\" (edited)\"\n", model.WebsocketEventPostEdited, testMessage + " (edited)", "", testNickname},
		{"deleted", "", model.WebsocketEventPostDeleted, testMessage, config.EventMsgDelete, testNickname},
	}

	for _, c := range cases {
		b, _, _ := newSendTestBridge(t, c.settings)

		got := receiveAll(b, newPostedMessage(c.eventType, testMessage))
		if assert.Len(t, got, 1, c.name) {
			assert.Equal(t, c.wantText, got[0].Text, c.name)
			assert.Equal(t, c.wantEvent, got[0].Event, c.name)
			assert.Equal(t, c.wantUser, got[0].Username, c.name)
			assert.Equal(t, "town-square", got[0].Channel, c.name)
			assert.Equal(t, "p1", got[0].ID, c.name)
			assert.Equal(t, "r1", got[0].ParentID, c.name)
		}
	}
}

func TestSkipMessageRules(t *testing.T) {
	cases := []struct {
		name     string
		settings string
		edit     func(*matterclient.Message)
		wantSkip bool
	}{
		{"normal post", "", func(*matterclient.Message) {}, false},
		{"EditDisable drops edits", "EditDisable=true\n", func(m *matterclient.Message) {
			m.Raw = model.NewWebSocketEvent(model.WebsocketEventPostEdited, testTeam, testChannel, "", nil, "").
				SetData(map[string]any{keyTeamID: testTeam})
		}, true},
		{"no post", "", func(m *matterclient.Message) { m.Post = nil }, true},
		{"sent by this bridge", "", nil, true},
		{"sent by the bot user", "", func(m *matterclient.Message) { m.Username = "bot" }, true},
		{"other team", "", func(m *matterclient.Message) { m.Raw = m.Raw.SetData(map[string]any{keyTeamID: "other"}) }, true},
		{"other event", "", func(m *matterclient.Message) {
			m.Raw = model.NewWebSocketEvent(model.WebsocketEventTyping, testTeam, testChannel, "", nil, "").
				SetData(map[string]any{keyTeamID: testTeam})
		}, true},
	}

	for _, c := range cases {
		b, _, _ := newSendTestBridge(t, c.settings)
		m := newPostedMessage(model.WebsocketEventPosted, testMessage)

		if c.edit != nil {
			c.edit(m)
		} else {
			m.Post.AddProp("matterbridge_"+b.uuid, true)
		}

		assert.Equal(t, c.wantSkip, b.skipMessage(m), c.name)
	}
}

func TestSkipMessageRelaysJoinsAndLeaves(t *testing.T) {
	cases := []struct {
		msgType   string
		wantEvent string
	}{
		{"system_add_to_channel", config.EventJoin},
		{"system_remove_from_channel", config.EventLeave},
		{"system_add_to_team", ""},
		{"system_remove_from_team", ""},
	}

	for _, c := range cases {
		for _, noSend := range []bool{false, true} {
			settings := ""
			if noSend {
				settings = "NoSendJoinPart=true\n"
			}

			b, _, remote := newSendTestBridge(t, settings)
			m := newPostedMessage(model.WebsocketEventPosted, "alice joined")
			m.Type = c.msgType

			assert.True(t, b.skipMessage(m), c.msgType)

			if noSend || c.wantEvent == "" {
				assert.Empty(t, remote, c.msgType)

				continue
			}

			select {
			case msg := <-remote:
				assert.Equal(t, c.wantEvent, msg.Event, c.msgType)
				assert.Equal(t, "alice joined", msg.Text, c.msgType)
				assert.Equal(t, "town-square", msg.Channel, c.msgType)
			default:
				t.Errorf("%s: no event sent to the gateway", c.msgType)
			}
		}
	}
}
