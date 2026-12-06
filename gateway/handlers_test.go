package gateway

import (
	"fmt"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/bridge/helper"
	"github.com/stretchr/testify/assert"
)

func TestIgnoreEvent(t *testing.T) {
	eventTests := map[string]struct {
		input  string
		dest   *bridge.Bridge
		output bool
	}{
		"avatar mattermost": {
			input:  config.EventAvatarDownload,
			dest:   &bridge.Bridge{Protocol: "mattermost"},
			output: false,
		},
		"avatar slack": {
			input:  config.EventAvatarDownload,
			dest:   &bridge.Bridge{Protocol: "slack"},
			output: true,
		},
		"avatar telegram": {
			input:  config.EventAvatarDownload,
			dest:   &bridge.Bridge{Protocol: "telegram"},
			output: true,
		},
	}

	gw := &Gateway{}
	for testname, testcase := range eventTests {
		output := gw.ignoreEvent(testcase.input, testcase.dest)
		assert.Equalf(t, testcase.output, output, "case '%s' failed", testname)
	}
}

func TestExtractNick(t *testing.T) {
	eventTests := map[string]struct {
		search         string
		extract        string
		username       string
		text           string
		resultUsername string
		resultText     string
	}{
		"test1": {
			search:         "fromsomething",
			extract:        "<(.*?)>\\s+",
			username:       "fromsomething",
			text:           "<userx> blahblah",
			resultUsername: "userx",
			resultText:     "blahblah",
		},
		"test2": {
			search: "<.*?bot>",
			//extract:        `\((.*?)\)\s+`,
			extract:        "\\((.*?)\\)\\s+",
			username:       "<matterbot>",
			text:           "(userx) blahblah (abc) test",
			resultUsername: "userx",
			resultText:     "blahblah (abc) test",
		},
	}
	//	gw := &Gateway{}
	for testname, testcase := range eventTests {
		resultUsername, resultText, _ := extractNick(testcase.search, testcase.extract, testcase.username, testcase.text)
		assert.Equalf(t, testcase.resultUsername, resultUsername, "case '%s' failed", testname)
		assert.Equalf(t, testcase.resultText, resultText, "case '%s' failed", testname)
	}
}

func TestHandleFilesComment(t *testing.T) {
	const text = "hello"

	file := func(comment string) any {
		var fi config.FileInfo

		fi.Name = "a.png"
		fi.Comment = comment

		return fi
	}

	tests := map[string]struct {
		text     string
		files    []any
		comments []string
	}{
		"text without comments goes to the first file": {
			text:     text,
			files:    []any{file(""), file("")},
			comments: []string{text, ""},
		},
		"existing comment is kept": {
			text:     text,
			files:    []any{file(""), file("caption")},
			comments: []string{"", "caption"},
		},
		"no text leaves files alone": {
			text:     "",
			files:    []any{file("")},
			comments: []string{""},
		},
	}

	for name, tc := range tests {
		var msg config.Message

		msg.Text = tc.text
		msg.Extra = map[string][]any{"file": tc.files}
		handleFilesComment(&msg)

		assert.Equalf(t, tc.text, msg.Text, "case '%s': text must not change", name)

		for i, f := range msg.Extra["file"] {
			fi, ok := f.(config.FileInfo)
			assert.Truef(t, ok, "case '%s' file %d is not a FileInfo", name, i)
			assert.Equalf(t, tc.comments[i], fi.Comment, "case '%s' file %d", name, i)
		}
	}
}

var handleMessageTestConfig = []byte(`
[irc.freenode]
server=""
[discord.test]
server=""
Reactions=true

[[gateway]]
    name = "bridge1"
    enable=true

    [[gateway.inout]]
    account = "irc.freenode"
    channel = "#wimtesting"

    [[gateway.inout]]
    account = "discord.test"
    channel = "general"
`)

func TestHandleMessageSkipsWhatTheDestinationShouldNotGet(t *testing.T) {
	const ircAccount = "irc.freenode"

	withReactionSupport(t, testDiscord)

	fromIRC := func(m *config.Message) {
		m.Channel, m.Account, m.Protocol = "#wimtesting", ircAccount, "irc"
	}
	fromDiscord := func(m *config.Message) {
		m.Channel, m.Account, m.Protocol = testDiscordChannel, testDiscordAccount, testDiscord
	}

	cases := []struct {
		name     string
		from     func(*config.Message)
		dest     string
		edit     func(*config.Message)
		wantSent bool
	}{
		{"plain message", fromIRC, testDiscordAccount, func(*config.Message) {}, true},
		{"typing, destination supports it", fromIRC, testDiscordAccount, func(m *config.Message) {
			m.Event = config.EventUserTyping
		}, true},
		{"typing, destination does not support it", fromDiscord, ircAccount, func(m *config.Message) {
			m.Event = config.EventUserTyping
		}, false},
		{"only a too-big file", fromIRC, testDiscordAccount, func(m *config.Message) {
			m.Text = ""
			m.Extra = map[string][]any{config.EventFileFailureSize: {config.FileInfo{Name: "f"}}}
		}, false},
		{"too-big file with text", fromIRC, testDiscordAccount, func(m *config.Message) {
			m.Extra = map[string][]any{config.EventFileFailureSize: {config.FileInfo{Name: "f"}}}
		}, true},
		{"join without ShowJoinPart", fromIRC, testDiscordAccount, func(m *config.Message) {
			m.Event = config.EventJoin
		}, false},
		{"reaction emptied by modifyMessage", fromIRC, testDiscordAccount, func(m *config.Message) {
			m.Event, m.Text = config.EventReactionAdd, ""
		}, false},
		{"no channel", fromIRC, testDiscordAccount, func(m *config.Message) { m.Channel = "" }, false},
	}

	for _, c := range cases {
		gw := maketestRouter(handleMessageTestConfig).Gateways[testGateway1]
		sent := &[]string{}
		dest := gw.Bridges[c.dest]
		dest.Bridger = &recordingBridger{Bridger: dest.Bridger, account: c.dest, sent: sent}

		msg := config.Message{Text: testText, Username: testUser, Gateway: testGateway1}
		c.from(&msg)
		c.edit(&msg)

		gw.handleMessage(&msg, dest)

		if c.wantSent {
			assert.Len(t, *sent, 1, c.name)
		} else {
			assert.Empty(t, *sent, c.name)
		}
	}
}

func TestHandleFilesLinksToTheFileItPlaces(t *testing.T) {
	dir := t.TempDir()
	r := maketestRouter(fmt.Appendf(nil, `
[general]
MediaDownloadPath=%q
MediaServerDownload="https://media.example/media"
%s`, dir, testconfig))
	gw := r.Gateways[testGateway1]

	for _, name := range []string{"7.png", "-1001234.png", "a b+c.tar.gz", "noext"} {
		data := []byte("data of " + name)
		msg := config.Message{Extra: map[string][]any{"file": {config.FileInfo{Name: name, Data: &data}}}}

		gw.handleFiles(&msg)

		fi, ok := msg.Extra["file"][0].(config.FileInfo)
		if !assert.True(t, ok, name) {
			continue
		}

		sha, file := helper.MediaServerFile(name, data)
		assert.Equal(t, "https://media.example/media/"+sha+"/"+file, fi.URL, name)

		placed, err := fs.ReadFile(os.DirFS(dir), strings.TrimPrefix(fi.URL, "https://media.example/media/"))
		if assert.NoError(t, err, "%s: the URL names the placed file", name) {
			assert.Equal(t, data, placed, name)
		}
	}
}
