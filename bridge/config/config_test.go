package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// setUnset registers name with t.Setenv, so the test restores it, then unsets it.
func setUnset(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	assert.NoError(t, os.Unsetenv(name))
}

func TestEnvOverridesSetting(t *testing.T) {
	t.Setenv("BETTERBRIDGE_GENERAL_REMOTENICKFORMAT", "from-env")

	logger, _ := test.NewNullLogger()
	cfg := NewConfigFromString(logger, []byte(`
[general]
RemoteNickFormat="from-file"
`))

	value, ok := cfg.GetString("general.RemoteNickFormat")
	assert.True(t, ok)
	assert.Equal(t, "from-env", value)
}

func TestMigrateLegacyEnv(t *testing.T) {
	const secret = "s3cret-token"

	t.Setenv("MATTERBRIDGE_TEST_OLDONLY", secret)
	setUnset(t, "BETTERBRIDGE_TEST_OLDONLY")
	t.Setenv("MATTERBRIDGE_TEST_BOTH", "old")
	t.Setenv("BETTERBRIDGE_TEST_BOTH", "new")
	t.Setenv("OTHER_TEST_VAR", "untouched")
	setUnset(t, "BETTERBRIDGE_OTHER_TEST_VAR")

	logger, hook := test.NewNullLogger()
	migrateLegacyEnv(logrus.NewEntry(logger))

	value, ok := os.LookupEnv("BETTERBRIDGE_TEST_OLDONLY")
	assert.True(t, ok, "an old variable is copied to the new name")
	assert.Equal(t, secret, value)
	assert.Equal(t, "new", os.Getenv("BETTERBRIDGE_TEST_BOTH"), "a set new variable wins")

	_, ok = os.LookupEnv("BETTERBRIDGE_OTHER_TEST_VAR")
	assert.False(t, ok, "other variables are not copied")

	var oldOnly, both int

	for _, entry := range hook.AllEntries() {
		assert.Equal(t, logrus.WarnLevel, entry.Level)
		assert.NotContains(t, entry.Message, secret, "values are never logged")

		switch {
		case strings.Contains(entry.Message, "MATTERBRIDGE_TEST_OLDONLY"):
			oldOnly++
		case strings.Contains(entry.Message, "MATTERBRIDGE_TEST_BOTH"):
			both++
		}
	}

	assert.Equal(t, 1, oldOnly)
	assert.Equal(t, 1, both)
}

func TestGetStringSlice2D(t *testing.T) {
	logger, hook := test.NewNullLogger()
	cfg := NewConfigFromString(logger, []byte(`
[general]
ReplaceMessages=[["a", "b"], ["c", "d"]]
ExtractNicks="not an array"
`))

	value, ok := cfg.GetStringSlice2D("general.ReplaceMessages")
	assert.True(t, ok)
	assert.Equal(t, [][]string{{"a", "b"}, {"c", "d"}}, value)
	assert.Empty(t, hook.AllEntries(), "a valid value is read without errors")

	value, ok = cfg.GetStringSlice2D("general.ReplaceNicks")
	assert.False(t, ok)
	assert.Nil(t, value)
	assert.Empty(t, hook.AllEntries(), "an unset key is not an error")

	value, ok = cfg.GetStringSlice2D("general.ExtractNicks")
	assert.False(t, ok)
	assert.Nil(t, value)

	if assert.Len(t, hook.AllEntries(), 1, "a value of the wrong type is reported") {
		assert.Equal(t, logrus.ErrorLevel, hook.LastEntry().Level)
	}
}

// writeConfig writes a config whose irc.test Nick is nick.
func writeConfig(t *testing.T, path, nick string) {
	t.Helper()

	require.NoError(t, os.WriteFile(path, []byte("[irc.test]\nNick=\""+nick+"\"\n"), 0o600))
}

// Settings are reloadable: a change to the config file is seen by readers, also while
// they read concurrently. Run with -race.
func TestConfigReloadsWhileBridgesRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "betterbridge.toml")
	writeConfig(t, path, "first")

	logger, _ := test.NewNullLogger()
	cfg := NewConfig(logger, path)
	cfg.SetVal("irc.test.Override", "kept")

	stop := make(chan struct{})
	done := make(chan struct{})

	go func() {
		defer close(done)

		for {
			select {
			case <-stop:
				return
			default:
				_, _ = cfg.GetString("irc.test.Nick")
			}
		}
	}()

	for i := range 5 {
		nick := "nick" + strconv.Itoa(i)
		writeConfig(t, path, nick)

		assert.Eventually(t, func() bool {
			got, _ := cfg.GetString("irc.test.Nick")
			return got == nick
		}, 5*time.Second, 10*time.Millisecond, "the reload of %s is seen", nick)
	}

	close(stop)
	<-done

	override, _ := cfg.GetString("irc.test.Override")
	assert.Equal(t, "kept", override, "values set at runtime survive a reload")
}
