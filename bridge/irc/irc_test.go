package birc

import (
	"bufio"
	"io"
	"net"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/lrstanley/girc"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	testBotNick   = "bot"
	testSender    = "alice: "
	testRelayNick = "alice/irc"
	testAccented  = "héllo"
	testAccount   = "irc.test"
	testText      = "hello"
	relayMsgCap   = "draft/relaymsg"
	ircTimeout    = 5 * time.Second
	actionMarker  = "\x01ACTION "
)

// onOff lists the values of a boolean setting, off first.
var onOff = []string{"false", "true"}

// fakeIRCServer answers a girc client's registration on one end of a net.Pipe and passes
// every other line the client sends to lines.
type fakeIRCServer struct {
	conn  net.Conn
	caps  string
	lines chan string
}

func (s *fakeIRCServer) serve() {
	scanner := bufio.NewScanner(s.conn)
	for scanner.Scan() {
		line := scanner.Text()

		switch {
		case strings.HasPrefix(line, "CAP LS"):
			s.write(":srv CAP * LS :" + s.caps)
		case strings.HasPrefix(line, "CAP REQ "):
			s.write(":srv CAP * ACK :" + strings.TrimPrefix(strings.TrimPrefix(line, "CAP REQ "), ":"))
		case strings.HasPrefix(line, "USER "):
			s.write(":srv 001 " + testBotNick + " :Welcome")
		case strings.HasPrefix(line, "PING "):
			s.write("PONG " + strings.TrimPrefix(line, "PING "))
		case strings.HasPrefix(line, "CAP "), strings.HasPrefix(line, "NICK "):
		default:
			s.lines <- line
		}
	}

	// Reading ends when the test closes the connection, so the error is expected.
	_ = scanner.Err()
}

func (s *fakeIRCServer) write(line string) {
	_, _ = io.WriteString(s.conn, line+"\r\n")
}

// next returns the next line the client sent after registering.
func (s *fakeIRCServer) next(t *testing.T) string {
	t.Helper()

	select {
	case line := <-s.lines:
		return normalized(line)
	case <-time.After(ircTimeout):
		t.Fatal("the client sent nothing")

		return ""
	}
}

// newConnectedTestBirc returns a bridge with a girc client registered with a fake server
// that offers caps (space separated).
func newConnectedTestBirc(t *testing.T, settings, caps string) (*Birc, *fakeIRCServer) {
	t.Helper()

	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var br bridge.Bridge

	br.Account, br.Log = testAccount, logrus.NewEntry(logger)
	br.Config = config.NewConfigFromString(logger, []byte("["+testAccount+"]\nMessageDelay=1\n"+settings))

	b, _ := New(&bridge.Config{Bridge: &br, Remote: make(chan config.Message, 10)}).(*Birc)

	client := girc.New(girc.Config{
		Server:        "irc.example.org",
		Port:          6667,
		Nick:          testBotNick,
		User:          testBotNick,
		Name:          testBotNick,
		AllowFlood:    true,
		SupportedCaps: supportedCaps(),
	})

	ready := make(chan struct{})
	// Capabilities are settled before the welcome; girc waits 2 seconds after it before
	// running CONNECTED handlers.
	client.Handlers.Add(girc.RPL_WELCOME, func(*girc.Client, girc.Event) { close(ready) })

	clientConn, serverConn := net.Pipe()
	server := &fakeIRCServer{conn: serverConn, caps: caps, lines: make(chan string, 100)}

	go server.serve()
	go func() { _ = client.MockConnect(clientConn) }()

	t.Cleanup(func() {
		client.Close()
		_ = serverConn.Close()
	})

	select {
	case <-ready:
	case <-time.After(ircTimeout):
		t.Fatal("the client did not register")
	}

	// girc records the acknowledged caps in another goroutine than the welcome handler.
	for capName := range strings.FieldsSeq(caps) {
		require.Eventually(t, func() bool { return client.HasCapability(capName) }, ircTimeout, time.Millisecond,
			"cap %s is enabled", capName)
	}

	b.i = client
	b.authDone, b.prefixDone = true, true

	return b, server
}

// sendAll runs doSend for msgs and returns the line the server got for each.
func sendAll(t *testing.T, b *Birc, server *fakeIRCServer, msgs ...config.Message) []string {
	t.Helper()

	b.Local = make(chan config.Message, len(msgs))
	for _, msg := range msgs {
		b.Local <- msg
	}

	close(b.Local)
	b.doSend()

	lines := make([]string, 0, len(msgs))
	for range msgs {
		lines = append(lines, server.next(t))
	}

	return lines
}

func outgoing(event string) config.Message {
	return config.Message{Username: testSender, Text: testText, Channel: testChannel, Event: event}
}

func TestDoSendPrivmsgActionAndNotice(t *testing.T) {
	for _, split := range onOff {
		b, server := newConnectedTestBirc(t, "MessageSplit="+split+"\n", "")

		lines := sendAll(t, b, server,
			outgoing(""), outgoing(config.EventUserAction), outgoing(config.EventNoticeIRC))

		assert.Equal(t, []string{
			"PRIVMSG " + testChannel + " :" + testSender + testText,
			"PRIVMSG " + testChannel + " :" + actionMarker + testSender + testText + "\x01",
			"NOTICE " + testChannel + " :" + testSender + testText,
		}, lines, "MessageSplit=%s", split)
	}
}

// sent passes a message with text through Send and doSend and returns every line the
// server got, waiting for more until none comes for a while.
func sent(t *testing.T, b *Birc, server *fakeIRCServer, text string) []string {
	t.Helper()

	b.Local = make(chan config.Message, 30)

	msg := outgoing("")
	msg.Text = text

	_, err := b.Send(msg)
	require.NoError(t, err)

	close(b.Local)
	b.doSend()

	lines := []string{server.next(t)}

	for {
		select {
		case line := <-server.lines:
			lines = append(lines, normalized(line))
		case <-time.After(200 * time.Millisecond):
			return lines
		}
	}
}

func TestSendWritesMarkdownAsIRCFormatting(t *testing.T) {
	const prefix = "PRIVMSG " + testChannel + " :" + testSender

	for _, split := range onOff {
		b, server := newConnectedTestBirc(t, "MessageSplit="+split+"\n", "")

		assert.Equal(t, []string{prefix + "\x02bold\x02 and \x1ditalic\x1d"},
			sent(t, b, server, "**bold** and *italic*"), "MessageSplit=%s", split)
	}

	b, server := newConnectedTestBirc(t, "DisableMarkdownParsing=true\n", "")
	assert.Equal(t, []string{prefix + "**bold**"}, sent(t, b, server, "**bold**"),
		"DisableMarkdownParsing keeps the marks")

	b, server = newConnectedTestBirc(t, "StripMarkdown=true\n", "")
	assert.Equal(t, []string{prefix + "bold"}, sent(t, b, server, "**bold**"), "StripMarkdown wins")
}

// A style that goes on over split lines is closed at the end of each line and opened
// again on the next, and the lines still fit MessageLength.
func TestSendKeepsFormattingOnSplitLines(t *testing.T) {
	const clipped = " [more]"

	b, server := newConnectedTestBirc(t, "MessageSplit=true\nMessageLength=60\nMessageClipped=\""+clipped+"\"\n", "")
	words := strings.Repeat("word ", 12) + "end"

	lines := sent(t, b, server, "**"+words+"**")
	assert.Greater(t, len(lines), 1, "the message is split")

	var texts []string

	for _, line := range lines {
		text := strings.TrimPrefix(line, "PRIVMSG "+testChannel+" :"+testSender)
		assert.True(t, strings.HasPrefix(text, "\x02") && strings.HasSuffix(text, "\x02"), "line %q", line)
		assert.LessOrEqual(t, len(testSender+text), 60, "line %q", line)

		texts = append(texts, strings.TrimSuffix(strings.Trim(text, "\x02"), clipped))
	}

	assert.Equal(t, words, strings.Join(texts, " "), "the lines hold the whole message")
}

// relayed returns a message as the gateway hands it over for RELAYMSG, with the nick
// already sanitized.
func relayed(event string) config.Message {
	msg := outgoing(event)
	msg.Username = testRelayNick

	return msg
}

func TestDoSendUsesRelayMsgWhenTheServerHasIt(t *testing.T) {
	for _, split := range onOff {
		b, server := newConnectedTestBirc(t, "UseRelayMsg=true\nMessageSplit="+split+"\n", relayMsgCap)

		lines := sendAll(t, b, server, relayed(""), relayed(config.EventUserAction))

		assert.Equal(t, []string{
			"RELAYMSG " + testChannel + " " + testRelayNick + " :" + testText,
			"RELAYMSG " + testChannel + " " + testRelayNick + " :" + actionMarker + testText + "\x01",
		}, lines, "MessageSplit=%s", split)
	}
}

func TestDoSendRelayMsgDoubleColonPrefix(t *testing.T) {
	for _, double := range onOff {
		b, server := newConnectedTestBirc(t, "UseRelayMsg=true\nDoubleColonPrefix="+double+"\n", relayMsgCap)

		single := relayed("")
		single.Text = ":word"

		sentence := relayed("")
		sentence.Text = ":two words"

		want := []string{
			"RELAYMSG " + testChannel + " " + testRelayNick + " ::word",
			"RELAYMSG " + testChannel + " " + testRelayNick + " ::two words",
		}
		if double == onOff[1] {
			want[0] = "RELAYMSG " + testChannel + " " + testRelayNick + " :::word"
		}

		assert.Equal(t, want, sendAll(t, b, server, single, sentence), "DoubleColonPrefix=%s", double)
	}
}

func TestDoSendFallsBackToPrivmsgWithoutRelayMsg(t *testing.T) {
	b, server := newConnectedTestBirc(t, "UseRelayMsg=true\n", "")

	lines := sendAll(t, b, server, outgoing(""))
	assert.Equal(t, []string{"PRIVMSG " + testChannel + " :" + testSender + testText}, lines)
}

func TestSendQueuesSplitOrWholeMessages(t *testing.T) {
	long := strings.Repeat("word ", 60)

	cases := []struct {
		settings string
		split    bool
	}{
		{"MessageSplit=true\nMessageLength=100\n", true},
		{"MessageSplit=false\nMessageLength=100\n", false},
	}

	for _, c := range cases {
		b, _ := newConnectedTestBirc(t, c.settings, "")
		b.Local = make(chan config.Message, 30)

		msg := outgoing("")
		msg.Text = long

		id, err := b.Send(msg)
		require.NoError(t, err, c.settings)
		assert.NotEmpty(t, id, c.settings)

		close(b.Local)

		var queued []config.Message
		for m := range b.Local {
			queued = append(queued, m)
		}

		if !c.split {
			assert.Equal(t, []string{long}, texts(queued), "%s: the message is queued whole", c.settings)
		} else {
			assert.Greater(t, len(queued), 1, c.settings)

			for _, m := range queued {
				assert.LessOrEqual(t, len(m.Text), 100, "%s: every line fits MessageLength", c.settings)
			}
		}

		if assert.NotEmpty(t, queued, c.settings) {
			assert.Equal(t, id, localIDOf(queued[0]), "%s: the first line carries the local ID", c.settings)

			for _, m := range queued[1:] {
				assert.False(t, isFirstLine(m), "%s: only the first line is marked", c.settings)
			}
		}
	}
}

func TestSendDropsLinesWhenTheQueueIsFull(t *testing.T) {
	b, _ := newConnectedTestBirc(t, "MessageSplit=true\nMessageLength=100\nMessageQueue=2\n", "")
	b.Local = make(chan config.Message, 30)

	msg := outgoing("")
	msg.Text = strings.Repeat("word ", 60)

	_, err := b.Send(msg)
	require.NoError(t, err)
	assert.Len(t, b.Local, 2)
}

func receive(t *testing.T, b *Birc, raw string) (config.Message, bool) {
	t.Helper()

	b.handlePrivMsg(b.i, *girc.ParseEvent(raw))

	select {
	case msg := <-b.Remote:
		return msg, true
	default:
		return config.Message{}, false
	}
}

func TestHandlePrivMsgForwardsMessagesActionsAndNotices(t *testing.T) {
	b, _ := newConnectedTestBirc(t, "", "")

	cases := []struct {
		raw       string
		wantText  string
		wantEvent string
	}{
		{":alice!id@host PRIVMSG #Chan :hello", "hello", ""},
		{":alice!id@host PRIVMSG #Chan :\x01ACTION waves\x01", "waves", config.EventUserAction},
		{":alice!id@host NOTICE #Chan :hello", "hello", config.EventNoticeIRC},
	}

	for _, c := range cases {
		msg, ok := receive(t, b, c.raw)
		if assert.True(t, ok, c.raw) {
			assert.Equal(t, c.wantText, msg.Text, c.raw)
			assert.Equal(t, c.wantEvent, msg.Event, c.raw)
			assert.Equal(t, "alice", msg.Username, c.raw)
			assert.Equal(t, "#chan", msg.Channel, c.raw)
			assert.Equal(t, "id@host", msg.UserID, c.raw)
		}
	}
}

func TestHandlePrivMsgSendsFormattingAsMarkdown(t *testing.T) {
	b, _ := newConnectedTestBirc(t, "", "")

	for _, raw := range []string{
		":alice!id@host PRIVMSG #Chan :\x02bold\x02 \x034red",
		":alice!id@host PRIVMSG #Chan :\x01ACTION \x02bold\x02 \x034red\x01",
		":alice!id@host NOTICE #Chan :\x02bold\x02 \x034red",
	} {
		msg, ok := receive(t, b, raw)
		if assert.True(t, ok, raw) {
			assert.Equal(t, "**bold** red", msg.Text, raw)
		}
	}
}

func TestHandlePrivMsgSkipsOtherMessages(t *testing.T) {
	b, _ := newConnectedTestBirc(t, "", "")

	for _, raw := range []string{
		":alice!id@host PRIVMSG #chan :\x01VERSION\x01",
		":alice!id@host PRIVMSG " + testBotNick + " :private",
		":" + testBotNick + "!id@host PRIVMSG #chan :own",
	} {
		_, ok := receive(t, b, raw)
		assert.False(t, ok, raw)
	}
}

func TestHandlePrivMsgConvertsCharsets(t *testing.T) {
	cases := []struct {
		settings string
		text     string
		want     string
	}{
		{"Charset=\"utf-8\"\n", testAccented, testAccented},
		{"Charset=\"iso-8859-1\"\n", "h\xe9llo", testAccented},
		{"Charset=\"autodetect\"\n", testAccented, testAccented},
	}

	for _, c := range cases {
		b, _ := newConnectedTestBirc(t, c.settings, "")

		msg, ok := receive(t, b, ":alice!id@host PRIVMSG #chan :"+c.text)
		if assert.True(t, ok, c.settings) {
			assert.Equal(t, c.want, msg.Text, c.settings)
		}
	}
}

func texts(msgs []config.Message) []string {
	out := make([]string, 0, len(msgs))
	for _, m := range msgs {
		out = append(out, m.Text)
	}

	return out
}

// normalized writes line with its last parameter always after a ":", so lines that only
// differ in that optional ":" compare equal.
func normalized(line string) string {
	event := girc.ParseEvent(line)
	if event == nil || len(event.Params) == 0 {
		return line
	}

	last := len(event.Params) - 1

	return strings.Join(append([]string{event.Command}, event.Params[:last]...), " ") + " :" + event.Params[last]
}

func TestIRCUserFallsBackAndTrimsUntilValid(t *testing.T) {
	cases := []struct {
		settings string
		want     string
	}{
		{"UserName=\"ident\"\nNick=\"nick\"\n", "ident"},
		{"Nick=\"nick\"\n", "nick"},
		{"UserName=\"@@ident\"\n", "ident"},
		{"UserName=\"@\"\n", "betterbridge"},
	}

	for _, c := range cases {
		logger := logrus.New()
		logger.SetOutput(io.Discard)

		var br bridge.Bridge

		br.Account, br.Log = testAccount, logrus.NewEntry(logger)
		br.Config = config.NewConfigFromString(logger, []byte("["+testAccount+"]\n"+c.settings))

		b := &Birc{Config: &bridge.Config{Bridge: &br}}

		assert.Equal(t, c.want, b.ircUser(), c.settings)
	}
}

// strictCapServer is an IRC server on TCP that, like real servers, rejects a whole
// CAP REQ when it asks for a capability the server does not offer. It counts the
// CAP LS requests and has no MOTD.
type strictCapServer struct {
	caps  string
	naks  chan string
	ln    net.Listener
	capLS atomic.Int32
}

func (s *strictCapServer) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()

	var offered []string

	for capability := range strings.FieldsSeq(s.caps) {
		name, _, _ := strings.Cut(capability, "=")
		offered = append(offered, name)
	}

	scanner := bufio.NewScanner(conn)

	for scanner.Scan() {
		line := scanner.Text()

		reply := ""

		switch {
		case strings.HasPrefix(line, "CAP LS"):
			s.capLS.Add(1)

			reply = ":srv CAP * LS :" + s.caps
		case strings.HasPrefix(line, "CAP REQ "):
			requested := strings.TrimPrefix(strings.TrimPrefix(line, "CAP REQ "), ":")
			reply = ":srv CAP * ACK :" + requested

			for capName := range strings.FieldsSeq(requested) {
				if !slices.Contains(offered, capName) {
					reply = ":srv CAP * NAK :" + requested
					s.naks <- requested

					break
				}
			}
		case strings.HasPrefix(line, "USER "):
			reply = ":srv 001 " + testBotNick + " :Welcome\r\n:srv 422 " + testBotNick + " :MOTD File is missing"
		case strings.HasPrefix(line, "PING "):
			reply = "PONG " + strings.TrimPrefix(line, "PING ")
		}

		if reply != "" {
			_, _ = io.WriteString(conn, reply+"\r\n")
		}
	}

	// Reading ends when the test closes the connection, so the error is expected.
	_ = scanner.Err()
}

// startStrictCapServer starts a strictCapServer offering caps and returns it with a
// bridge configured with settings to connect to it.
func startStrictCapServer(t *testing.T, caps, settings string) (*strictCapServer, *Birc) {
	t.Helper()

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	server := &strictCapServer{caps: caps, naks: make(chan string, 10), ln: ln}

	t.Cleanup(func() { _ = ln.Close() })

	go func() {
		conn, err := ln.Accept()
		if err == nil {
			server.serve(conn)
		}
	}()

	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var br bridge.Bridge

	br.Account, br.Log = testAccount, logrus.NewEntry(logger)
	br.Config = config.NewConfigFromString(logger, []byte("["+testAccount+"]\nServer=\""+ln.Addr().String()+
		"\"\nNick=\""+testBotNick+"\"\n"+settings))

	b, _ := New(&bridge.Config{Bridge: &br, Remote: make(chan config.Message, 10)}).(*Birc)

	return server, b
}

// The RELAYMSG separator comes from the CAP LS sent while registering, so the bridge
// doesn't ask for the capabilities again after the welcome.
func TestConnectReadsRelayMsgSeparatorWhileRegistering(t *testing.T) {
	server, b := startStrictCapServer(t, relayMsgCap+"=/ echo-message", "UseRelayMsg=true\n")
	require.NoError(t, b.Connect())
	t.Cleanup(func() { b.i.Close() })

	assert.Eventually(t, func() bool { return b.GetString("RelayMsgSep") == "/" }, 2*ircTimeout, 10*time.Millisecond,
		"separator read")
	assert.Never(t, func() bool { return server.capLS.Load() > 1 }, ircTimeout, 10*time.Millisecond,
		"CAP LS sent again")
}

// The bridge enables every capability it wants that the server offers, and asks for
// none the server does not offer, so a server without the draft tags still gives it
// echo-message.
func TestConnectEnablesOfferedCapabilities(t *testing.T) {
	server, b := startStrictCapServer(t, "message-tags echo-message", "")
	require.NoError(t, b.Connect())
	t.Cleanup(func() { b.i.Close() })

	for capName := range strings.FieldsSeq(server.caps) {
		assert.Eventually(t, func() bool { return b.i.HasCapability(capName) }, 2*ircTimeout, 10*time.Millisecond,
			"cap %s is enabled", capName)
	}

	select {
	case requested := <-server.naks:
		t.Errorf("the bridge asked for capabilities the server does not offer: %s", requested)
	default:
	}
}
