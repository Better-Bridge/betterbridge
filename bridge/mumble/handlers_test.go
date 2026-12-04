package bmumble

import (
	"io"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"layeh.com/gumble/gumble"
)

const (
	testChannelID    uint32 = 7
	testOtherChannel uint32 = 8
)

func newJoinLeaveTestBridge(settings string) (*Bmumble, chan config.Message) {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var br bridge.Bridge

	br.Account, br.Log = "mumble.test", logrus.NewEntry(logger)
	br.Config = config.NewConfigFromString(logger, []byte("[mumble.test]\n"+settings))

	remote := make(chan config.Message, 1)

	return &Bmumble{Config: &bridge.Config{Bridge: &br, Remote: remote}, Channel: new(testChannelID)}, remote
}

func userChange(changeType gumble.UserChangeType, channelID uint32) *gumble.UserChangeEvent {
	return &gumble.UserChangeEvent{
		Type: changeType,
		User: &gumble.User{Name: "alice", Channel: &gumble.Channel{ID: channelID}},
	}
}

func TestHandleJoinLeaveReportsChangesInOurChannel(t *testing.T) {
	cases := []struct {
		name      string
		event     *gumble.UserChangeEvent
		wantText  string
		wantEvent string
	}{
		{"kicked", userChange(gumble.UserChangeKicked, testOtherChannel), "alice was kicked", config.EventLeave},
		{"banned", userChange(gumble.UserChangeBanned, testOtherChannel), "alice was banned", config.EventLeave},
		{"disconnected here", userChange(gumble.UserChangeDisconnected, testChannelID), "alice left", config.EventLeave},
		{"connected here", userChange(gumble.UserChangeConnected, testChannelID), "alice joined", config.EventJoin},
		{"moved here", userChange(gumble.UserChangeChannel, testChannelID), "alice joined", config.EventJoin},
		{"moved away", userChange(gumble.UserChangeChannel, testOtherChannel), "alice left", config.EventLeave},
	}

	for _, c := range cases {
		b, remote := newJoinLeaveTestBridge("")

		b.handleJoinLeave(c.event)

		select {
		case msg := <-remote:
			assert.Equal(t, c.wantText, msg.Text, c.name)
			assert.Equal(t, c.wantEvent, msg.Event, c.name)
			assert.Equal(t, systemUsername, msg.Username, c.name)
			assert.Equal(t, "7", msg.Channel, c.name)
		default:
			t.Errorf("%s: no message sent to the gateway", c.name)
		}
	}
}

func TestHandleJoinLeaveIgnoresOtherChannelsAndDisabledSetting(t *testing.T) {
	cases := []struct {
		name     string
		settings string
		event    *gumble.UserChangeEvent
	}{
		{"connected elsewhere", "", userChange(gumble.UserChangeConnected, testOtherChannel)},
		{"disconnected elsewhere", "", userChange(gumble.UserChangeDisconnected, testOtherChannel)},
		{"NoSendJoinPart", "NoSendJoinPart=true\n", userChange(gumble.UserChangeConnected, testChannelID)},
	}

	for _, c := range cases {
		b, remote := newJoinLeaveTestBridge(c.settings)

		b.handleJoinLeave(c.event)
		assert.Empty(t, remote, c.name)
	}
}
