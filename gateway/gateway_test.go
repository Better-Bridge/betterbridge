package gateway

import (
	"fmt"
	"io"
	"strconv"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/gateway/bridgemap"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/suite"
)

var testconfig = []byte(`
[irc.freenode]
server=""
[mattermost.test]
server=""
[discord.test]
server=""
[slack.test]
server=""

[[gateway]]
    name = "bridge1"
    enable=true

    [[gateway.inout]]
    account = "irc.freenode"
    channel = "#wimtesting"

    [[gateway.inout]]
    account = "discord.test"
    channel = "general"

    [[gateway.inout]]
    account="slack.test"
    channel="testing"
	`)

var testconfig2 = []byte(`
[irc.freenode]
server=""
[mattermost.test]
server=""
[discord.test]
server=""
[slack.test]
server=""

[[gateway]]
    name = "bridge1"
    enable=true

    [[gateway.in]]
    account = "irc.freenode"
    channel = "#wimtesting"

    [[gateway.inout]]
    account = "discord.test"
    channel = "general"

    [[gateway.out]]
    account="slack.test"
    channel="testing"
[[gateway]]
    name = "bridge2"
    enable=true

    [[gateway.in]]
    account = "irc.freenode"
    channel = "#wimtesting2"

    [[gateway.out]]
    account = "discord.test"
    channel = "general2"
	`)

var testconfig3 = []byte(`
[irc.zzz]
server=""
[telegram.zzz]
server=""
[slack.zzz]
server=""
[[gateway]]
name="bridge"
enable=true

    [[gateway.inout]]
    account="irc.zzz"
    channel="#main"

    [[gateway.inout]]
    account="telegram.zzz"
    channel="-1111111111111"

    [[gateway.inout]]
    account="slack.zzz"
    channel="irc"

[[gateway]]
name="announcements"
enable=true

    [[gateway.in]]
    account="telegram.zzz"
    channel="-2222222222222"

    [[gateway.out]]
    account="irc.zzz"
    channel="#main"

    [[gateway.out]]
    account="irc.zzz"
    channel="#main-help"

    [[gateway.out]]
    account="telegram.zzz"
    channel="--333333333333"

    [[gateway.out]]
    account="slack.zzz"
    channel="general"

[[gateway]]
name="bridge2"
enable=true

    [[gateway.inout]]
    account="irc.zzz"
    channel="#main-help"

    [[gateway.inout]]
    account="telegram.zzz"
    channel="--444444444444"


[[gateway]]
name="bridge3"
enable=true

    [[gateway.inout]]
    account="irc.zzz"
    channel="#main-telegram"

    [[gateway.inout]]
    account="telegram.zzz"
    channel="--333333333333"
`)

const (
	ircTestAccount    = "irc.zzz"
	tgTestAccount     = "telegram.zzz"
	slackTestAccount  = "slack.zzz"
	testGateway       = "bridge"
	testGateway1      = "bridge1"
	testGateway2      = "bridge2"
	testGateway3      = "bridge3"
	testAnnouncements = "announcements"
	testMainChannel   = "#main"
	testHelpChannel   = "#main-help"
	testTgChannel3    = "--333333333333"
	testDirInOut      = "inout"
	testDirOut        = "out"
	testText          = "a text message"
	testABC           = "abc"
	testUser          = "user"
)

func maketestRouter(input []byte) *Router {
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	cfg := config.NewConfigFromString(logger, input)

	r, err := NewRouter(logger, cfg, bridgemap.FullMap)
	if err != nil {
		fmt.Println(err)
	}

	return r
}

func TestNewRouter(t *testing.T) {
	r := maketestRouter(testconfig)
	assert.Equal(t, 1, len(r.Gateways))
	assert.Equal(t, 3, len(r.Gateways[testGateway1].Bridges))
	assert.Equal(t, 3, len(r.Gateways[testGateway1].Channels))
	r = maketestRouter(testconfig2)
	assert.Equal(t, 2, len(r.Gateways))
	assert.Equal(t, 3, len(r.Gateways[testGateway1].Bridges))
	assert.Equal(t, 2, len(r.Gateways[testGateway2].Bridges))
	assert.Equal(t, 3, len(r.Gateways[testGateway1].Channels))
	assert.Equal(t, 2, len(r.Gateways[testGateway2].Channels))
	assert.Equal(t, &config.ChannelInfo{
		Name:        testDiscordChannel,
		Direction:   testDirInOut,
		ID:          "generaldiscord.test",
		Account:     testDiscordAccount,
		SameChannel: map[string]bool{testGateway1: false},
	}, r.Gateways[testGateway1].Channels["generaldiscord.test"])
}

func TestGetDestChannel(t *testing.T) {
	r := maketestRouter(testconfig2)

	msg := &config.Message{Text: "test", Channel: testDiscordChannel, Account: testDiscordAccount, Gateway: testGateway1, Protocol: "discord", Username: "test"}
	for _, br := range r.Gateways[testGateway1].Bridges {
		switch br.Account {
		case testDiscordAccount:
			assert.Equal(t, []config.ChannelInfo{{
				Name:        testDiscordChannel,
				Account:     testDiscordAccount,
				Direction:   testDirInOut,
				ID:          "generaldiscord.test",
				SameChannel: map[string]bool{testGateway1: false},
				Options:     config.ChannelOptions{Key: ""},
			}}, r.Gateways[testGateway1].getDestChannel(msg, *br))
		case "slack.test":
			assert.Equal(t, []config.ChannelInfo{{
				Name:        "testing",
				Account:     "slack.test",
				Direction:   testDirOut,
				ID:          "testingslack.test",
				SameChannel: map[string]bool{testGateway1: false},
				Options:     config.ChannelOptions{Key: ""},
			}}, r.Gateways[testGateway1].getDestChannel(msg, *br))
		case "irc.freenode":
			assert.Equal(t, []config.ChannelInfo(nil), r.Gateways[testGateway1].getDestChannel(msg, *br))
		}
	}
}

func TestGetDestChannelAdvanced(t *testing.T) {
	r := maketestRouter(testconfig3)

	var msgs []*config.Message

	i := 0

	for _, gw := range r.Gateways {
		for _, channel := range gw.Channels {
			msgs = append(msgs, &config.Message{Text: "text" + strconv.Itoa(i), Channel: channel.Name, Account: channel.Account, Gateway: gw.Name, Username: testUser + strconv.Itoa(i)})
			i++
		}
	}

	hits := make(map[string]int)

	for _, gw := range r.Gateways {
		for _, br := range gw.Bridges {
			for _, msg := range msgs {
				channels := gw.getDestChannel(msg, *br)
				if gw.Name != msg.Gateway {
					assert.Equal(t, []config.ChannelInfo(nil), channels)
					continue
				}

				switch gw.Name {
				case testGateway:
					if (msg.Channel == testMainChannel || msg.Channel == "-1111111111111" || msg.Channel == "irc") &&
						(msg.Account == ircTestAccount || msg.Account == tgTestAccount || msg.Account == slackTestAccount) {
						hits[gw.Name]++

						switch br.Account {
						case ircTestAccount:
							assert.Equal(t, []config.ChannelInfo{{
								Name:        testMainChannel,
								Account:     ircTestAccount,
								Direction:   testDirInOut,
								ID:          "#mainirc.zzz",
								SameChannel: map[string]bool{testGateway: false},
								Options:     config.ChannelOptions{Key: ""},
							}}, channels)
						case tgTestAccount:
							assert.Equal(t, []config.ChannelInfo{{
								Name:        "-1111111111111",
								Account:     tgTestAccount,
								Direction:   testDirInOut,
								ID:          "-1111111111111telegram.zzz",
								SameChannel: map[string]bool{testGateway: false},
								Options:     config.ChannelOptions{Key: ""},
							}}, channels)
						case slackTestAccount:
							assert.Equal(t, []config.ChannelInfo{{
								Name:        "irc",
								Account:     slackTestAccount,
								Direction:   testDirInOut,
								ID:          "ircslack.zzz",
								SameChannel: map[string]bool{testGateway: false},
								Options:     config.ChannelOptions{Key: ""},
							}}, channels)
						}
					}
				case testGateway2:
					if (msg.Channel == testHelpChannel || msg.Channel == "--444444444444") &&
						(msg.Account == ircTestAccount || msg.Account == tgTestAccount) {
						hits[gw.Name]++

						switch br.Account {
						case ircTestAccount:
							assert.Equal(t, []config.ChannelInfo{{
								Name:        testHelpChannel,
								Account:     ircTestAccount,
								Direction:   testDirInOut,
								ID:          "#main-helpirc.zzz",
								SameChannel: map[string]bool{testGateway2: false},
								Options:     config.ChannelOptions{Key: ""},
							}}, channels)
						case tgTestAccount:
							assert.Equal(t, []config.ChannelInfo{{
								Name:        "--444444444444",
								Account:     tgTestAccount,
								Direction:   testDirInOut,
								ID:          "--444444444444telegram.zzz",
								SameChannel: map[string]bool{testGateway2: false},
								Options:     config.ChannelOptions{Key: ""},
							}}, channels)
						}
					}
				case testGateway3:
					if (msg.Channel == "#main-telegram" || msg.Channel == testTgChannel3) &&
						(msg.Account == ircTestAccount || msg.Account == tgTestAccount) {
						hits[gw.Name]++

						switch br.Account {
						case ircTestAccount:
							assert.Equal(t, []config.ChannelInfo{{
								Name:        "#main-telegram",
								Account:     ircTestAccount,
								Direction:   testDirInOut,
								ID:          "#main-telegramirc.zzz",
								SameChannel: map[string]bool{testGateway3: false},
								Options:     config.ChannelOptions{Key: ""},
							}}, channels)
						case tgTestAccount:
							assert.Equal(t, []config.ChannelInfo{{
								Name:        testTgChannel3,
								Account:     tgTestAccount,
								Direction:   testDirInOut,
								ID:          "--333333333333telegram.zzz",
								SameChannel: map[string]bool{testGateway3: false},
								Options:     config.ChannelOptions{Key: ""},
							}}, channels)
						}
					}
				case testAnnouncements:
					if msg.Channel != "-2222222222222" && msg.Account != "telegram" {
						assert.Equal(t, []config.ChannelInfo(nil), channels)
						continue
					}

					hits[gw.Name]++

					switch br.Account {
					case ircTestAccount:
						assert.Len(t, channels, 2)
						assert.Contains(t, channels, config.ChannelInfo{
							Name:        testMainChannel,
							Account:     ircTestAccount,
							Direction:   testDirOut,
							ID:          "#mainirc.zzz",
							SameChannel: map[string]bool{testAnnouncements: false},
							Options:     config.ChannelOptions{Key: ""},
						})
						assert.Contains(t, channels, config.ChannelInfo{
							Name:        testHelpChannel,
							Account:     ircTestAccount,
							Direction:   testDirOut,
							ID:          "#main-helpirc.zzz",
							SameChannel: map[string]bool{testAnnouncements: false},
							Options:     config.ChannelOptions{Key: ""},
						})
					case slackTestAccount:
						assert.Equal(t, []config.ChannelInfo{{
							Name:        testDiscordChannel,
							Account:     slackTestAccount,
							Direction:   testDirOut,
							ID:          "generalslack.zzz",
							SameChannel: map[string]bool{testAnnouncements: false},
							Options:     config.ChannelOptions{Key: ""},
						}}, channels)
					case tgTestAccount:
						assert.Equal(t, []config.ChannelInfo{{
							Name:        testTgChannel3,
							Account:     tgTestAccount,
							Direction:   testDirOut,
							ID:          "--333333333333telegram.zzz",
							SameChannel: map[string]bool{testAnnouncements: false},
							Options:     config.ChannelOptions{Key: ""},
						}}, channels)
					}
				}
			}
		}
	}

	assert.Equal(t, map[string]int{testGateway3: 4, testGateway: 9, testAnnouncements: 3, testGateway2: 4}, hits)
}

type ignoreTestSuite struct {
	suite.Suite

	gw *Gateway
}

func TestIgnoreSuite(t *testing.T) {
	s := &ignoreTestSuite{}
	suite.Run(t, s)
}

func (s *ignoreTestSuite) SetupSuite() {
	logger := logrus.New()
	logger.SetOutput(io.Discard)
	s.gw = &Gateway{logger: logrus.NewEntry(logger)}
}

func (s *ignoreTestSuite) TestIgnoreTextEmpty() {
	extraFile := make(map[string][]any)
	extraAttach := make(map[string][]any)
	extraFailure := make(map[string][]any)

	extraFile["file"] = append(extraFile["file"], config.FileInfo{})
	extraAttach["attachments"] = append(extraAttach["attachments"], []string{})
	extraFailure[config.EventFileFailureSize] = append(extraFailure[config.EventFileFailureSize], config.FileInfo{})

	msgTests := map[string]struct {
		input  *config.Message
		output bool
	}{
		"usertyping": {
			input:  &config.Message{Event: config.EventUserTyping},
			output: false,
		},
		"file attach": {
			input:  &config.Message{Extra: extraFile},
			output: false,
		},
		"attachments": {
			input:  &config.Message{Extra: extraAttach},
			output: false,
		},
		config.EventFileFailureSize: {
			input:  &config.Message{Extra: extraFailure},
			output: false,
		},
		"nil extra": {
			input:  &config.Message{Extra: nil},
			output: true,
		},
		"empty": {
			input:  &config.Message{},
			output: true,
		},
	}
	for testname, testcase := range msgTests {
		output := s.gw.ignoreTextEmpty(testcase.input)
		s.Assert().Equalf(testcase.output, output, "case '%s' failed", testname)
	}
}

func (s *ignoreTestSuite) TestIgnoreTexts() {
	msgTests := map[string]struct {
		input  string
		re     []string
		output bool
	}{
		"no regex": {
			input:  testText,
			re:     []string{},
			output: false,
		},
		"simple regex": {
			input:  testText,
			re:     []string{"text"},
			output: true,
		},
		"multiple regex fail": {
			input:  testText,
			re:     []string{testABC, "123$"},
			output: false,
		},
		"multiple regex pass": {
			input:  testText,
			re:     []string{"lala", "sage$"},
			output: true,
		},
	}
	for testname, testcase := range msgTests {
		output := s.gw.ignoreText(testcase.input, testcase.re)
		s.Assert().Equalf(testcase.output, output, "case '%s' failed", testname)
	}
}

func (s *ignoreTestSuite) TestIgnoreNicks() {
	msgTests := map[string]struct {
		input  string
		re     []string
		output bool
	}{
		"no entry": {
			input:  testUser,
			re:     []string{},
			output: false,
		},
		"one entry": {
			input:  testUser,
			re:     []string{testUser},
			output: true,
		},
		"multiple entries": {
			input:  testUser,
			re:     []string{testABC, testUser},
			output: true,
		},
		"multiple entries fail": {
			input:  testUser,
			re:     []string{testABC, "def"},
			output: false,
		},
	}
	for testname, testcase := range msgTests {
		output := s.gw.ignoreText(testcase.input, testcase.re)
		s.Assert().Equalf(testcase.output, output, "case '%s' failed", testname)
	}
}

func BenchmarkTengo(b *testing.B) {
	msg := &config.Message{Username: testUser, Text: "blah testing", Account: "protocol.account", Channel: "mychannel"}
	for range b.N {
		err := modifyInMessageTengo("bench.tengo", msg)
		if err != nil {
			return
		}
	}
}
