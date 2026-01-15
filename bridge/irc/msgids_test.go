package birc

import (
	"strings"
	"testing"

	"github.com/lrstanley/girc"
	"github.com/matterbridge-org/matterbridge/bridge/config"
	"github.com/stretchr/testify/assert"
)

const (
	testServerID = "srv1"
	testNick     = "alice"
)

func TestMsgIDsEchoLinksLocalAndServerIDs(t *testing.T) {
	ids := newMsgIDs()
	ids.sent("#Chan", "<nick> hello", "mbirc-1")
	ids.echoed("#chan", "<nick> hello", testServerID)

	id, ok := ids.toServer("mbirc-1")
	assert.True(t, ok)
	assert.Equal(t, testServerID, id)
	assert.Equal(t, "mbirc-1", ids.toGateway(testServerID), "a reply to our message maps back to the gateway's ID")
}

func TestMsgIDsUnmatchedEchoIsIgnored(t *testing.T) {
	ids := newMsgIDs()
	ids.sent("#chan", "<nick> hello", "mbirc-1")
	ids.echoed("#chan", "something else", testServerID)

	_, ok := ids.toServer("mbirc-1")
	assert.False(t, ok)

	ids.echoed("#chan", "<nick> hello", "srv2")

	id, ok := ids.toServer("mbirc-1")
	assert.True(t, ok, "the pending line is still matched after an unrelated echo")
	assert.Equal(t, "srv2", id)
}

func TestMsgIDsMissingEchoIsSkipped(t *testing.T) {
	ids := newMsgIDs()
	ids.sent("#chan", "first", "mbirc-1")
	ids.sent("#chan", "second", "mbirc-2")
	ids.echoed("#chan", "second", "srv2")

	_, ok := ids.toServer("mbirc-1")
	assert.False(t, ok, "a line whose echo never came gets no server ID")

	id, ok := ids.toServer("mbirc-2")
	assert.True(t, ok)
	assert.Equal(t, "srv2", id)

	ids.echoed("#chan", "first", "srv3")
	_, ok = ids.toServer("mbirc-1")
	assert.False(t, ok, "skipped lines are dropped from the queue")
}

func TestMsgIDsSplitLineMatchesByPrefix(t *testing.T) {
	ids := newMsgIDs()
	ids.sent("#chan", "a long line that was split", "mbirc-1")
	ids.echoed("#chan", "a long line", testServerID)

	id, ok := ids.toServer("mbirc-1")
	assert.True(t, ok)
	assert.Equal(t, testServerID, id)
}

func TestMsgIDsChannelsAreSeparate(t *testing.T) {
	ids := newMsgIDs()
	ids.sent("#one", "hello", "mbirc-1")
	ids.echoed("#two", "hello", testServerID)

	_, ok := ids.toServer("mbirc-1")
	assert.False(t, ok)
}

func TestMsgIDsPendingQueueIsBounded(t *testing.T) {
	ids := newMsgIDs()
	for range maxPendingEcho + 10 {
		ids.sent("#chan", "line", "")
	}

	assert.Len(t, ids.pending["#chan"], maxPendingEcho)
}

func TestMsgIDsToServer(t *testing.T) {
	ids := newMsgIDs()
	ids.received(testServerID)

	id, ok := ids.toServer(testServerID)
	assert.True(t, ok, "a msgid received from the server is used as is")
	assert.Equal(t, testServerID, id)

	_, ok = ids.toServer("discord 123")
	assert.False(t, ok, "an ID the server never sent is not used")

	_, ok = ids.toServer("mbirc-unknown")
	assert.False(t, ok, "a local ID without an echo has no server ID")
}

func TestNewMsgIDHasLocalPrefix(t *testing.T) {
	assert.True(t, strings.HasPrefix(newMsgID(), localIDPrefix))
}

func TestLocalIDMarksOnlyACopy(t *testing.T) {
	msg := config.Message{Extra: map[string][]any{"file": {"x"}}}

	first := withLocalID(msg, "mbirc-1")
	assert.True(t, isFirstLine(first))
	assert.Equal(t, "mbirc-1", localIDOf(first))
	assert.Equal(t, []any{"x"}, first.Extra["file"])

	assert.False(t, isFirstLine(msg), "the original message is not changed")
	assert.Empty(t, localIDOf(msg))

	edit := withLocalID(config.Message{ID: testServerID}, "")
	assert.True(t, isFirstLine(edit), "the first line of an edit is marked too")
	assert.Empty(t, localIDOf(edit))
}

func TestApplyMessageTags(t *testing.T) {
	b := &Birc{ids: newMsgIDs()}
	b.ids.sent("#chan", "<nick> hi", "mbirc-1")
	b.ids.echoed("#chan", "<nick> hi", "srv-ours")

	cases := []struct {
		name       string
		tags       girc.Tags
		wantID     string
		wantParent string
		wantUser   string
	}{
		{"new message", girc.Tags{tagMsgID: testServerID}, testServerID, "", testNick},
		{"no tags", girc.Tags{}, "", "", testNick},
		{"reply to our message", girc.Tags{tagMsgID: "srv2", "+reply": "srv-ours"}, "srv2", "mbirc-1", testNick},
		{"draft reply tag", girc.Tags{tagMsgID: "srv3", "+draft/reply": testServerID}, "srv3", testServerID, testNick},
		{"edit", girc.Tags{tagMsgID: "srv4", "+draft/edit": testServerID}, testServerID, "", testNick},
		{"display name", girc.Tags{"+draft/display-name": "Alice A"}, "", "", "Alice A"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rmsg := config.Message{Username: testNick}
			b.applyMessageTags(&rmsg, girc.Event{Tags: c.tags})

			assert.Equal(t, c.wantID, rmsg.ID)
			assert.Equal(t, c.wantParent, rmsg.ParentID)
			assert.Equal(t, c.wantUser, rmsg.Username)
		})
	}

	id, ok := b.ids.toServer(testServerID)
	assert.True(t, ok, "received msgids can be replied to")
	assert.Equal(t, testServerID, id)
}
