package bmatrix

import (
	"strings"
	"testing"

	"github.com/sirupsen/logrus"
	logtest "github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// logsContaining returns the logged messages that contain text.
func logsContaining(hook *logtest.Hook, text string) []string {
	var found []string

	for _, entry := range hook.AllEntries() {
		if strings.Contains(entry.Message, text) {
			found = append(found, entry.Message)
		}
	}

	return found
}

// MxID, Token and DeviceID are always logged on connect: users copy them from the log
// into their config (see docs/protocols/matrix/README.md).
func TestConnectAlwaysLogsTheSessionCredentials(t *testing.T) {
	const (
		configuredToken  = "configured-token"
		configuredDevice = "CFGDEV"
	)

	cases := []struct {
		name     string
		settings string
		token    string
		deviceID string
	}{
		{
			"configured credentials",
			"MxID=\"" + testBot.String() + "\"\nToken=\"" + configuredToken + "\"\nDeviceID=\"" + configuredDevice + "\"\n",
			configuredToken, configuredDevice,
		},
		{"password login", "Login=\"bot\"\nPassword=\"pw\"\n", testLoginToken, testLoginDevice},
	}

	for _, c := range cases {
		b, _ := newSendTestBridge(t, "Server=\"{SERVER}\"\n"+c.settings)
		hook := logtest.NewLocal(b.Log.Logger)

		require.NoError(t, b.Connect(), c.name)
		assert.NotEmpty(t, logsContaining(hook, "MxID: "+testBot.String()), c.name)
		assert.NotEmpty(t, logsContaining(hook, "Token: "+c.token), c.name)
		assert.NotEmpty(t, logsContaining(hook, "Device ID: "+c.deviceID), c.name)
	}
}

func TestHandleAvatarLogsTheActualError(t *testing.T) {
	b, _ := newSendTestBridge(t, "")
	hook := logtest.NewLocal(b.Log.Logger)
	b.Log.Logger.SetLevel(logrus.DebugLevel)

	// Nothing listens on port 1, so the GET fails.
	assert.Empty(t, b.handleAvatar("http://127.0.0.1:1/avatar.png"))

	if assert.NotEmpty(t, hook.AllEntries()) {
		assert.NotContains(t, hook.LastEntry().Message, "<nil>")
	}
}

// A sender without an avatar has nothing to fetch.
func TestHandleAvatarSkipsAnEmptyURL(t *testing.T) {
	b, _ := newSendTestBridge(t, "")
	hook := logtest.NewLocal(b.Log.Logger)
	b.Log.Logger.SetLevel(logrus.DebugLevel)

	assert.Empty(t, b.handleAvatar(""))
	assert.Empty(t, hook.AllEntries(), "no fetch is tried or logged")
}

func TestPlainUsername(t *testing.T) {
	uut := newMatrixUsername("MyUser")

	assert.Equal(t, "MyUser", uut.formatted)
	assert.Equal(t, "MyUser", uut.plain)
}

func TestHTMLUsername(t *testing.T) {
	uut := newMatrixUsername("<b>MyUser</b>")

	assert.Equal(t, "<b>MyUser</b>", uut.formatted)
	assert.Equal(t, "MyUser", uut.plain)
}

func TestFancyUsername(t *testing.T) {
	uut := newMatrixUsername("<MyUser>")

	assert.Equal(t, "&lt;MyUser&gt;", uut.formatted)
	assert.Equal(t, "<MyUser>", uut.plain)
}

func TestSetupEncryptionNeedsSessionFileAndPickleKey(t *testing.T) {
	for _, settings := range []string{"", "SessionFile=\"s.db\"\n", "PickleKey=\"key\"\n"} {
		b, _ := newSendTestBridge(t, settings)

		assert.Nil(t, b.setupEncryption(), settings)
		assert.Nil(t, b.mc.Crypto, settings)
	}
}
