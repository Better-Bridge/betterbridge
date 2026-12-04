package bmsteams

import (
	"io"
	"testing"
	"time"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	msgraph "github.com/yaegashi/msgraph.go/beta"
)

const testBotID = "bot"

var (
	testCreated = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	testEdited  = testCreated.Add(time.Minute)
)

func newChatMessage(id, userID string, edited *time.Time) *msgraph.ChatMessage {
	msg := &msgraph.ChatMessage{
		CreatedDateTime:      new(testCreated),
		LastModifiedDateTime: edited,
		Body:                 &msgraph.ItemBody{Content: new("hello")},
	}
	msg.ID = new(id)

	if userID != "" {
		msg.From = &msgraph.IdentitySet{User: &msgraph.Identity{ID: new(userID), DisplayName: new("Alice")}}
	}

	return msg
}

func newPollTestBridge() (*Bmsteams, chan config.Message) {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var br bridge.Bridge

	br.Account, br.Log = "msteams.test", logrus.NewEntry(logger)
	br.Config = config.NewConfigFromString(logger, []byte("[msteams.test]\n"))

	remote := make(chan config.Message, 1)

	return &Bmsteams{Config: &bridge.Config{Bridge: &br, Remote: remote}, botID: testBotID}, remote
}

func TestIsSeenOnlyForTheLatestRecordedVersion(t *testing.T) {
	cases := []struct {
		name     string
		recorded *time.Time
		edited   *time.Time
		want     bool
	}{
		{name: "unknown message", want: false},
		{name: "recorded, not edited", recorded: &testCreated, want: true},
		{name: "edited after it was recorded", recorded: &testCreated, edited: &testEdited, want: false},
		{name: "edit recorded", recorded: &testEdited, edited: &testEdited, want: true},
	}

	for _, c := range cases {
		msgmap := map[string]time.Time{}
		if c.recorded != nil {
			msgmap["1"] = *c.recorded
		}

		assert.Equal(t, c.want, isSeen(msgmap, newChatMessage("1", "alice", c.edited)), c.name)
	}
}

func TestHandlePolledMessageForwardsOtherUsers(t *testing.T) {
	b, remote := newPollTestBridge()
	msgmap := map[string]time.Time{}

	b.handlePolledMessage("general", msgmap, newChatMessage("1", "alice", &testEdited))

	select {
	case rmsg := <-remote:
		assert.Equal(t, "hello", rmsg.Text)
		assert.Equal(t, "Alice", rmsg.Username)
		assert.Equal(t, "alice", rmsg.UserID)
		assert.Equal(t, "1", rmsg.ID)
		assert.Equal(t, "general", rmsg.Channel)
	default:
		t.Fatal("message from another user was not sent to the gateway")
	}

	assert.Equal(t, testEdited, msgmap["1"], "a forwarded message is recorded at its last change")
}

func TestHandlePolledMessageSkipsOwnAndNonUserMessages(t *testing.T) {
	b, remote := newPollTestBridge()
	msgmap := map[string]time.Time{}

	b.handlePolledMessage("general", msgmap, newChatMessage("own", testBotID, nil))
	b.handlePolledMessage("general", msgmap, newChatMessage("system", "", nil))

	assert.Empty(t, remote, "own and non-user messages are not sent to the gateway")
	assert.Equal(t, testCreated, msgmap["own"], "own messages are recorded so they are not seen again")
	assert.NotContains(t, msgmap, "system")
}
