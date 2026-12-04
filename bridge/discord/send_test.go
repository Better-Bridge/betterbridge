package bdiscord

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/bridge/discord/transmitter"
	"github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testSentID       = "1001"
	testWebhookID    = "77"
	testWebhookToken = "tok"
	testSender       = "alice: "
	testMessage      = "hello"
	testAuthor       = "alice"
	testNick         = "Ali"
	testServer       = "Home"
	keyContent       = "content"
	pathMessages     = "/channels/" + testChannel + "/messages"
	pathWebhook      = "/webhooks/" + testWebhookID + "/" + testWebhookToken
)

type discordRequest struct {
	method string
	path   string
	body   map[string]any
}

// fakeDiscord records the REST requests it gets and answers each with a message testSentID.
// PATCH requests fail with 404 when failEdits is set.
type fakeDiscord struct {
	sync.Mutex

	requests  []discordRequest
	failEdits bool
	// routes answers GET requests for a path with a fixed JSON body.
	routes map[string]func(r *http.Request) string
}

func (f *fakeDiscord) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	var body map[string]any

	_ = json.NewDecoder(r.Body).Decode(&body)

	f.Lock()
	path := strings.TrimPrefix(r.URL.Path, "/api/v9")
	f.requests = append(f.requests, discordRequest{method: r.Method, path: path, body: body})
	failEdits := f.failEdits
	route := f.routes[path]
	f.Unlock()

	w.Header().Set("Content-Type", "application/json")

	if route != nil && r.Method == http.MethodGet {
		_, _ = io.WriteString(w, route(r))

		return
	}

	if failEdits && r.Method == http.MethodPatch {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"message":"Unknown Message","code":10008}`)

		return
	}

	_, _ = io.WriteString(w, `{"id":"`+testSentID+`","channel_id":"`+testChannel+`"}`)
}

// matching returns the recorded requests with the given method whose path starts with prefix.
func (f *fakeDiscord) matching(method, prefix string) []discordRequest {
	f.Lock()
	defer f.Unlock()

	var found []discordRequest

	for _, r := range f.requests {
		if r.method == method && strings.HasPrefix(r.path, prefix) {
			found = append(found, r)
		}
	}

	return found
}

// redirectTransport sends every request to the fake server instead of Discord.
type redirectTransport struct {
	target *url.URL
}

func (rt redirectTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.URL.Scheme, r.URL.Host = rt.target.Scheme, rt.target.Host

	return http.DefaultTransport.RoundTrip(r)
}

// newSendTestBridge returns a bridge whose Discord session talks to a fake REST API, with
// testChannel named "general" and a webhook registered for it.
func newSendTestBridge(t *testing.T, settings string) (*Bdiscord, *fakeDiscord, chan config.Message) {
	t.Helper()

	fake := &fakeDiscord{}
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)

	target, err := url.Parse(server.URL)
	require.NoError(t, err)

	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var br bridge.Bridge

	br.Account, br.Log = "discord.test", logrus.NewEntry(logger)
	br.Config = config.NewConfigFromString(logger, []byte("[discord.test]\n"+settings))
	br.General = &config.Protocol{}

	remote := make(chan config.Message, 1)

	b, _ := New(&bridge.Config{Bridge: &br, Remote: remote}).(*Bdiscord)
	b.guildID, b.userID, b.nick = testGuild, testBot, "bridgebot"
	b.channels = []*discordgo.Channel{{ID: testChannel, Name: "general", Type: discordgo.ChannelTypeGuildText}}

	b.c, err = discordgo.New("Bot test")
	require.NoError(t, err)

	b.c.Client = &http.Client{Transport: redirectTransport{target: target}}
	b.c.MaxRestRetries = 0

	b.transmitter = transmitter.New(b.c, testGuild, "betterbridge", false)
	b.transmitter.Log = b.Log
	b.transmitter.AddWebhook(testChannel, &discordgo.Webhook{ID: testWebhookID, Token: testWebhookToken})

	return b, fake, remote
}

func newOutgoing() *config.Message {
	return &config.Message{Username: testSender, Text: testMessage, Channel: "general", Account: "irc.test"}
}

func TestBotUserDeletesOnlyWithAnID(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")
	msg := newOutgoing()
	msg.Event = config.EventMsgDelete

	_, err := b.handleEventBotUser(msg, testChannel)
	require.NoError(t, err)
	assert.Empty(t, fake.requests)

	msg.ID = "500"

	_, err = b.handleEventBotUser(msg, testChannel)
	require.NoError(t, err)
	assert.Len(t, fake.matching(http.MethodDelete, pathMessages+"/500"), 1)
}

func TestBotUserDeletesUploadedFiles(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")
	b.cache.Add(cFileUpload+"native", "600")

	msg := newOutgoing()
	msg.Event, msg.ID = config.EventFileDelete, "native"

	_, err := b.handleEventBotUser(msg, testChannel)
	require.NoError(t, err)
	assert.Len(t, fake.matching(http.MethodDelete, pathMessages+"/600"), 1)
	assert.False(t, b.cache.Contains(cFileUpload+"native"), "the upload is forgotten once deleted")

	_, err = b.handleEventBotUser(msg, testChannel)
	require.ErrorIs(t, err, errFileNotFound)
}

func TestBotUserEditsEveryPart(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")
	msg := newOutgoing()
	msg.ID = "500;501"

	id, err := b.handleEventBotUser(msg, testChannel)

	require.NoError(t, err)
	assert.Equal(t, "500;501", id)

	first := fake.matching(http.MethodPatch, pathMessages+"/500")
	second := fake.matching(http.MethodPatch, pathMessages+"/501")

	if assert.Len(t, first, 1) && assert.Len(t, second, 1) {
		assert.Equal(t, testSender+testMessage, first[0].body[keyContent])
		assert.Equal(t, testSender+"((obsoleted by edit))", second[0].body[keyContent])
	}
}

func TestBotUserSendsNewMessagesAndReplies(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")
	msg := newOutgoing()
	msg.ParentID = "400"

	id, err := b.handleEventBotUser(msg, testChannel)

	require.NoError(t, err)
	assert.Equal(t, testSentID, id)

	sent := fake.matching(http.MethodPost, pathMessages)
	if assert.Len(t, sent, 1) {
		assert.Equal(t, testSender+testMessage, sent[0].body[keyContent])

		ref, _ := sent[0].body["message_reference"].(map[string]any)
		assert.Equal(t, "400", ref["message_id"])
	}
}

func TestBotUserSendsExtraNoticesFirst(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")
	msg := newOutgoing()
	msg.Extra = map[string][]any{config.EventFileFailureSize: {config.FileInfo{Name: "big.png"}}}

	_, err := b.handleEventBotUser(msg, testChannel)
	require.NoError(t, err)

	sent := fake.matching(http.MethodPost, pathMessages)
	if assert.Len(t, sent, 2) {
		assert.Contains(t, sent[0].body[keyContent], "big.png")
		assert.Equal(t, testSender+testMessage, sent[1].body[keyContent])
	}
}

func TestWebhookSendsOnlyMessageEvents(t *testing.T) {
	cases := []struct {
		event    string
		wantSent bool
	}{
		{"", true},
		{config.EventUserAction, true},
		{config.EventJoinLeave, true},
		{config.EventJoin, true},
		{config.EventLeave, true},
		{config.EventTopicChange, true},
		{config.EventAvatarDownload, false},
		{config.EventUserTyping, false},
	}

	for _, c := range cases {
		b, fake, _ := newSendTestBridge(t, "")
		msg := newOutgoing()
		msg.Event = c.event

		id, err := b.handleEventWebhook(msg, testChannel)
		require.NoError(t, err, c.event)

		sent := fake.matching(http.MethodPost, pathWebhook)
		if !c.wantSent {
			assert.Empty(t, sent, c.event)
			assert.Empty(t, id, c.event)

			continue
		}

		assert.Equal(t, testSentID, id, c.event)

		if assert.Len(t, sent, 1, c.event) {
			assert.Equal(t, testMessage, sent[0].body[keyContent], c.event)
			assert.Equal(t, testSender, sent[0].body["username"], c.event)
		}
	}
}

func TestWebhookSkipsEmptyMessagesAndClipsUsernames(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")
	msg := newOutgoing()
	msg.Text = ""

	_, err := b.handleEventWebhook(msg, testChannel)
	require.NoError(t, err)
	assert.Empty(t, fake.requests, "empty messages are not sent")

	msg = newOutgoing()
	msg.Username = strings.Repeat("u", 40)

	_, err = b.handleEventWebhook(msg, testChannel)
	require.NoError(t, err)

	sent := fake.matching(http.MethodPost, pathWebhook)
	if assert.Len(t, sent, 1) {
		assert.Equal(t, strings.Repeat("u", 32), sent[0].body["username"], "Discord allows at most 32 characters")
	}
}

func TestWebhookEditsAndFallsBackToSending(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")
	msg := newOutgoing()
	msg.ID = "500"

	id, err := b.handleEventWebhook(msg, testChannel)
	require.NoError(t, err)
	assert.Equal(t, "500", id)
	assert.Len(t, fake.matching(http.MethodPatch, pathWebhook+"/messages/500"), 1)
	assert.Empty(t, fake.matching(http.MethodPost, pathWebhook))

	b, fake, _ = newSendTestBridge(t, "")
	fake.failEdits = true

	id, err = b.handleEventWebhook(newOutgoingWithID("500"), testChannel)
	require.NoError(t, err)
	assert.Equal(t, testSentID, id, "a failed edit is sent as a new message")
	assert.Len(t, fake.matching(http.MethodPost, pathWebhook), 1)
}

func newOutgoingWithID(id string) *config.Message {
	msg := newOutgoing()
	msg.ID = id

	return msg
}

func newMessageCreate(content string) *discordgo.MessageCreate {
	return &discordgo.MessageCreate{Message: &discordgo.Message{
		ID:        "900",
		ChannelID: testChannel,
		GuildID:   testGuild,
		Content:   content,
		Author:    &discordgo.User{ID: "u1", Username: testAuthor, Discriminator: "1234", Avatar: "av"},
	}}
}

func TestMessageCreateForwardsMessages(t *testing.T) {
	cases := []struct {
		name     string
		settings string
		edit     func(*discordgo.MessageCreate)
		wantUser string
		wantText string
		want     func(*testing.T, config.Message)
	}{
		{"nick from the member list", "", func(*discordgo.MessageCreate) {}, testNick, testMessage, nil},
		{"UseUserName", "UseUserName=true\n", func(*discordgo.MessageCreate) {}, testAuthor, testMessage, nil},
		{"UseDiscriminator", "UseUserName=true\nUseDiscriminator=true\n", func(*discordgo.MessageCreate) {},
			"alice#1234", testMessage, nil},
		{"webhook message", "UseDiscriminator=true\n", func(m *discordgo.MessageCreate) { m.WebhookID = "w" },
			testAuthor, testMessage, nil},
		{"action", "", func(m *discordgo.MessageCreate) { m.Content = "_waves_" }, testNick, "waves",
			func(t *testing.T, msg config.Message) { assert.Equal(t, config.EventUserAction, msg.Event) }},
		{"reply in the same channel", "QuoteDisable=true\n", func(m *discordgo.MessageCreate) {
			m.MessageReference = &discordgo.MessageReference{ChannelID: testChannel, MessageID: "800"}
		}, testNick, testMessage, func(t *testing.T, msg config.Message) { assert.Equal(t, "800", msg.ParentID) }},
	}

	for _, c := range cases {
		b, _, remote := newSendTestBridge(t, c.settings)
		b.userMemberMap["u1"] = &discordgo.Member{Nick: testNick, User: &discordgo.User{ID: "u1"}}

		m := newMessageCreate(testMessage)
		c.edit(m)

		b.messageCreate(b.c, m)

		select {
		case msg := <-remote:
			assert.Equal(t, c.wantUser, msg.Username, c.name)
			assert.Equal(t, c.wantText, msg.Text, c.name)
			assert.Equal(t, "general", msg.Channel, c.name)
			assert.Equal(t, "900", msg.ID, c.name)
			assert.Equal(t, "@alice", msg.UserID, c.name)

			if c.want != nil {
				c.want(t, msg)
			}
		default:
			t.Errorf("%s: no message sent to the gateway", c.name)
		}
	}
}

func TestMessageCreateSkipsOtherMessages(t *testing.T) {
	cases := []struct {
		name string
		edit func(*discordgo.MessageCreate)
	}{
		{"other guild", func(m *discordgo.MessageCreate) { m.GuildID = "elsewhere" }},
		{"our own message", func(m *discordgo.MessageCreate) { m.Author.Username = "bridgebot" }},
		{"our own webhook", func(m *discordgo.MessageCreate) { m.Author.ID, m.Author.Bot = testWebhookID, true }},
		{"empty message", func(m *discordgo.MessageCreate) { m.Content = "" }},
	}

	for _, c := range cases {
		b, _, remote := newSendTestBridge(t, "")
		b.userMemberMap["u1"] = &discordgo.Member{Nick: testNick, User: &discordgo.User{ID: "u1"}}

		m := newMessageCreate(testMessage)
		c.edit(m)

		b.messageCreate(b.c, m)
		assert.Empty(t, remote, c.name)
	}
}

func TestBotTokenPrefixes(t *testing.T) {
	assert.Equal(t, "Bot abc", botToken("abc"))
	assert.Equal(t, "Bot abc", botToken("Bot abc"))
	assert.Equal(t, "abc", botToken("User abc"))
}

func TestFindGuildByNameOrID(t *testing.T) {
	guilds := []*discordgo.UserGuild{{ID: "g1", Name: testServer}, {ID: "g2", Name: "Other"}}

	for _, server := range []string{testServer, "g1", "ID:g1"} {
		b, fake, _ := newSendTestBridge(t, "Server=\""+server+"\"\n")
		b.guildID, b.channels = "", nil
		fake.routes = map[string]func(*http.Request) string{
			"/guilds/g1/channels": func(*http.Request) string { return `[{"id":"` + testChannel + `","name":"general","type":0}]` },
		}

		require.NoError(t, b.findGuild(guilds), server)
		assert.Equal(t, "g1", b.guildID, server)

		if assert.Len(t, b.channels, 1, server) {
			assert.Equal(t, testChannel, b.channels[0].ID, server)
		}
	}
}

func TestFindGuildErrorsReleaseTheChannelLock(t *testing.T) {
	cases := []struct {
		name    string
		server  string
		guilds  []*discordgo.UserGuild
		wantErr error
	}{
		{"no match", "Missing", []*discordgo.UserGuild{{ID: "g1", Name: testServer}}, errServerNotFound},
		{"no guilds", testServer, nil, errServerNotFound},
		{"two matches", testServer, []*discordgo.UserGuild{{ID: "g1", Name: testServer}, {ID: "g2", Name: testServer}}, errMultipleServers},
	}

	for _, c := range cases {
		b, fake, _ := newSendTestBridge(t, "Server=\""+c.server+"\"\n")
		b.guildID = ""
		fake.routes = map[string]func(*http.Request) string{
			"/guilds/g1/channels": func(*http.Request) string { return "[]" },
			"/guilds/g2/channels": func(*http.Request) string { return "[]" },
		}

		require.ErrorIs(t, b.findGuild(c.guilds), c.wantErr, c.name)

		if assert.True(t, b.channelsMutex.TryLock(), "%s: channelsMutex is released", c.name) {
			b.channelsMutex.Unlock()
		}
	}
}

func TestLoadMembersReadsEveryPage(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")
	fake.routes = map[string]func(*http.Request) string{
		"/guilds/" + testGuild + "/members": func(r *http.Request) string {
			switch r.URL.Query().Get("after") {
			case "":
				return `[{"user":{"id":"u1","username":"alice"},"nick":"Ali"}]`
			case "u1":
				return `[{"user":{"id":"u2","username":"bob"}}]`
			default:
				return "[]"
			}
		},
	}

	require.NoError(t, b.loadMembers())

	assert.Contains(t, b.userMemberMap, "u1")
	assert.Contains(t, b.userMemberMap, "u2")
	assert.Contains(t, b.nickMemberMap, testAuthor)
	assert.Contains(t, b.nickMemberMap, testNick)
	assert.Contains(t, b.nickMemberMap, "bob")
}

func TestMessageTextAddsEmbedsOnlyWithShowEmbeds(t *testing.T) {
	embed := &discordgo.MessageEmbed{Title: "Title", Description: "embedded"}

	for _, show := range []bool{false, true} {
		b, _, _ := newSendTestBridge(t, "ShowEmbeds="+strconv.FormatBool(show)+"\n")

		m := newMessageCreate(testMessage)
		m.Embeds = []*discordgo.MessageEmbed{embed}

		want := testMessage
		if show {
			want += b.handleEmbed(embed)
		}

		assert.Equal(t, want, b.messageText(m), "ShowEmbeds=%t", show)
	}
}

// getNick runs concurrently from Discord event handlers, so learning a new member must
// not race with other lookups. Run with -race to check.
func TestGetNickLearnsMembersConcurrently(t *testing.T) {
	b, fake, _ := newSendTestBridge(t, "")

	const users = 8

	fake.routes = map[string]func(*http.Request) string{}

	for i := range users {
		id := "u" + strconv.Itoa(i)
		fake.routes["/guilds/"+testGuild+"/members/"+id] = func(*http.Request) string {
			return `{"user":{"id":"` + id + `","username":"user` + id + `"},"nick":"nick` + id + `"}`
		}
	}

	var wg sync.WaitGroup

	for i := range users {
		id := "u" + strconv.Itoa(i)

		wg.Go(func() {
			assert.Equal(t, "nick"+id, b.getNick(&discordgo.User{ID: id, Username: "user" + id}, testGuild))
		})
	}

	wg.Wait()

	for i := range users {
		id := "u" + strconv.Itoa(i)

		assert.Contains(t, b.userMemberMap, id)
		assert.Contains(t, b.nickMemberMap, "nick"+id)
	}
}
