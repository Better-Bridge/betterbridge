package birc

import (
	"strings"
	"testing"
	"time"

	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/lrstanley/girc"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	// labelCaps are the capabilities a server needs for labelled RELAYMSG lines.
	labelCaps    = relayMsgCap + " " + messageTagsCap + " " + labeledResponseCap
	relayLocalID = "mbirc-relayed"
)

// relayLine sends msg with RELAYMSG on a server that has labeled-response and returns
// the raw line and its label.
func relayLine(t *testing.T, b *Birc, server *fakeIRCServer, msg config.Message) (string, string) {
	t.Helper()

	require.True(t, b.sendRelayMsg(msg))

	select {
	case raw := <-server.lines:
		event := girc.ParseEvent(raw)
		require.NotNil(t, event, raw)

		label, ok := event.Tags.Get(tagLabel)
		require.True(t, ok, "line %q has a label", raw)

		return raw, label
	case <-time.After(ircTimeout):
		t.Fatal("the client sent nothing")

		return "", ""
	}
}

// noLine fails if the client sends anything for a while.
func noLine(t *testing.T, server *fakeIRCServer) {
	t.Helper()

	select {
	case raw := <-server.lines:
		t.Errorf("the client sent %q", raw)
	case <-time.After(200 * time.Millisecond):
	}
}

// Every RELAYMSG line carries its own label when the server has labeled-response.
func TestRelayMsgLinesAreLabelled(t *testing.T) {
	b, server := newConnectedTestBirc(t, "UseRelayMsg=true\n", labelCaps)

	first, firstLabel := relayLine(t, b, server, relayed(""))
	_, secondLabel := relayLine(t, b, server, relayed(""))

	assert.Equal(t, "RELAYMSG "+testChannel+" "+testRelayNick+" :"+testText, normalized(first))
	assert.NotEqual(t, firstLabel, secondLabel)
}

// A RELAYMSG line the server refuses is sent again as a PRIVMSG with the relayed nick
// in front of the text, whatever the reason for the refusal.
func TestRefusedRelayMsgIsSentAsPrivmsg(t *testing.T) {
	for _, reason := range []string{"PRIVS_NEEDED :You cannot relay messages to this channel",
		errInvalidNick + " :Invalid nickname"} {
		b, server := newConnectedTestBirc(t, "UseRelayMsg=true\n", labelCaps)

		_, label := relayLine(t, b, server, relayed(""))
		b.handleRelayMsgRefused(b.i, *girc.ParseEvent("@label=" + label + " :srv FAIL RELAYMSG " + reason))

		assert.Equal(t, "PRIVMSG "+testChannel+" :<"+testRelayNick+"> "+testText, server.next(t), reason)

		b.handleRelayMsgRefused(b.i, *girc.ParseEvent("@label=" + label + " :srv FAIL RELAYMSG " + reason))
		noLine(t, server)
	}
}

func TestRefusedRelayMsgActionStaysAnAction(t *testing.T) {
	b, server := newConnectedTestBirc(t, "UseRelayMsg=true\n", labelCaps)

	_, label := relayLine(t, b, server, relayed(config.EventUserAction))
	b.handleRelayMsgRefused(b.i, *girc.ParseEvent("@label=" + label + " :srv FAIL RELAYMSG PRIVS_NEEDED :no"))

	assert.Equal(t, "PRIVMSG "+testChannel+" :"+actionMarker+"<"+testRelayNick+"> "+testText+"\x01", server.next(t))
}

// Only a FAIL for a RELAYMSG line the bridge sent with that label sends anything.
func TestOtherFailsSendNothing(t *testing.T) {
	b, server := newConnectedTestBirc(t, "UseRelayMsg=true\n", labelCaps)

	_, label := relayLine(t, b, server, relayed(""))

	for _, raw := range []string{
		":srv FAIL RELAYMSG PRIVS_NEEDED :no label",
		"@label=rm-unknown :srv FAIL RELAYMSG PRIVS_NEEDED :unknown label",
		"@label=" + label + " :srv FAIL CHATHISTORY INVALID_PARAMS :another command",
		"@label=" + label + " :srv FAIL",
	} {
		b.handleRelayMsgRefused(b.i, *girc.ParseEvent(raw))
	}

	noLine(t, server)
}

// sentTags sends msg with RELAYMSG and returns the tags of the line the server got.
func sentTags(t *testing.T, b *Birc, server *fakeIRCServer, msg config.Message) girc.Tags {
	t.Helper()

	require.True(t, b.sendRelayMsg(msg))

	select {
	case raw := <-server.lines:
		event := girc.ParseEvent(raw)
		require.NotNil(t, event, raw)

		return event.Tags
	case <-time.After(ircTimeout):
		t.Fatal("the client sent nothing")

		return nil
	}
}

// An edit or a reply sent with RELAYMSG refers to the server msgid of the RELAYMSG line
// it edits or answers, learnt from that line's echo.
func TestRelayMsgEditAndReplyCarryTags(t *testing.T) {
	const serverID = "srv-original"

	b, server := newConnectedTestBirc(t, "UseRelayMsg=true\nNick=\""+testBotNick+"\"\n",
		relayMsgCap+" "+messageTagsCap+" echo-message")

	original := withLocalID(relayed(""), relayLocalID)
	sentTags(t, b, server, original)
	b.handleEcho(b.i, *girc.ParseEvent("@draft/relaymsg=" + testBotNick + ";msgid=" + serverID + " :" +
		testRelayNick + "!~u@host PRIVMSG " + testChannel + " :" + testText))

	edit := withLocalID(relayed(""), "")
	edit.ID = relayLocalID
	tags := sentTags(t, b, server, edit)
	got, _ := tags.Get("+draft/edit")
	assert.Equal(t, serverID, got, "edit tag")

	reply := withLocalID(relayed(""), "mbirc-2")
	reply.ParentID = relayLocalID
	tags = sentTags(t, b, server, reply)
	got, _ = tags.Get("+reply")
	assert.Equal(t, serverID, got, "reply tag")

	later := relayed("")
	later.ParentID = relayLocalID
	tags = sentTags(t, b, server, later)
	_, ok := tags.Get("+reply")
	assert.False(t, ok, "only the first line of a split message carries the tags")
}

// The echo of a RELAYMSG line from someone else's bridge links nothing.
func TestOtherRelayEchoIsNotOurs(t *testing.T) {
	b, server := newConnectedTestBirc(t, "UseRelayMsg=true\nNick=\""+testBotNick+"\"\n",
		relayMsgCap+" "+messageTagsCap+" echo-message")

	sentTags(t, b, server, withLocalID(relayed(""), relayLocalID))
	b.handleEcho(b.i, *girc.ParseEvent("@draft/relaymsg=otherbot;msgid=srv-other :" +
		testRelayNick + "!~u@host PRIVMSG " + testChannel + " :" + testText))

	_, ok := b.ids.toServer(relayLocalID)
	assert.False(t, ok)
}

// Without labeled-response the lines go out as before, without a label.
func TestRelayMsgWithoutLabeledResponseHasNoLabel(t *testing.T) {
	b, server := newConnectedTestBirc(t, "UseRelayMsg=true\n", relayMsgCap)

	require.True(t, b.sendRelayMsg(relayed("")))

	select {
	case raw := <-server.lines:
		assert.False(t, strings.HasPrefix(raw, "@"), "line %q", raw)
	case <-time.After(ircTimeout):
		t.Fatal("the client sent nothing")
	}
}

// A long message leaves room in every line for the marks a refused line gets, so the
// PRIVMSG sent instead still fits MessageLength.
func TestRelayMsgSplitLeavesRoomForTheFallback(t *testing.T) {
	const length = 80

	b, _ := newConnectedTestBirc(t, "UseRelayMsg=true\nMessageSplit=true\nMessageLength=80\n",
		labelCaps)

	msg := relayed("")
	msg.Text = strings.Repeat("x", 300) // no spaces, so every line is filled to the last byte

	b.Local = make(chan config.Message, 30)
	b.queueSplit(msg, "", b.handlePrefix(&msg))
	close(b.Local)

	for line := range b.Local {
		fallback := "PRIVMSG " + line.Channel + " :" + relayFallbackOpen + line.Username + relayFallbackClose + line.Text
		assert.LessOrEqual(t, len(fallback), length, "line %q", fallback)
	}
}
