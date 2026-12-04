package bslack

import (
	"io"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newConfiguredBridge returns a slack.test bridge with the given settings.
func newConfiguredBridge(settings string) *Bslack {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	var br bridge.Bridge

	br.Account, br.Protocol, br.Log = "slack.test", "slack", logrus.NewEntry(logger)
	br.Config = config.NewConfigFromString(logger, []byte("[slack.test]\n"+settings))

	var cfg bridge.Config

	cfg.Bridge, cfg.Remote = &br, make(chan config.Message, 10)

	return newBridge(&cfg)
}

// Legacy Connect's choices that need no connection to Slack; the token ones start RTM.
func TestLegacyConnect(t *testing.T) {
	t.Run("without a connection method", func(t *testing.T) {
		b := &BLegacy{Bslack: newConfiguredBridge("")}

		require.ErrorIs(t, b.Connect(), errNoConnectionMethodLegacy)
	})

	t.Run("with only a webhook URL it only sends", func(t *testing.T) {
		b := &BLegacy{Bslack: newConfiguredBridge("WebhookURL=\"http://hook.invalid/x\"\n")}

		require.NoError(t, b.Connect())
		require.NotNil(t, b.mh)
		assert.Equal(t, "http://hook.invalid/x", b.mh.Url)
		assert.True(t, b.mh.DisableServer)
		assert.Nil(t, b.sc)
	})

	t.Run("with a bind address it receives by webhook", func(t *testing.T) {
		b := &BLegacy{Bslack: newConfiguredBridge("WebhookBindAddress=\"127.0.0.1:0\"\n")}

		require.NoError(t, b.Connect())
		require.NotNil(t, b.mh)
		assert.Equal(t, "127.0.0.1:0", b.mh.BindAddress)
		assert.False(t, b.mh.DisableServer)
		assert.Nil(t, b.sc)
	})
}
