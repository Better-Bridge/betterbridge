package main

import (
	"os"
	"testing"

	"github.com/sirupsen/logrus"
	"github.com/sirupsen/logrus/hooks/test"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveConfigPath(t *testing.T) {
	cases := []struct {
		name     string
		files    []string
		path     string
		explicit bool
		want     string
		warnings int
	}{
		{"only the new file", []string{defaultConfig}, defaultConfig, false, defaultConfig, 0},
		{"only the old file", []string{legacyConfig}, defaultConfig, false, legacyConfig, 1},
		{"both files", []string{defaultConfig, legacyConfig}, defaultConfig, false, defaultConfig, 1},
		{"no file", nil, defaultConfig, false, defaultConfig, 0},
		{"explicit path", []string{legacyConfig}, "missing.toml", true, "missing.toml", 0},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Chdir(t.TempDir())

			for _, name := range c.files {
				require.NoError(t, os.WriteFile(name, nil, 0o600))
			}

			logger, hook := test.NewNullLogger()

			got := resolveConfigPath(logrus.NewEntry(logger), c.path, c.explicit)

			assert.Equal(t, c.want, got)
			assert.Len(t, hook.AllEntries(), c.warnings)
		})
	}
}

func TestTrimSourcePath(t *testing.T) {
	assert.Equal(t, "gateway/router.go", trimSourcePath("/src/betterbridge/gateway/router.go"))
	assert.Equal(t, "gateway/router.go", trimSourcePath("/src/matterbridge/gateway/router.go"))
	assert.Equal(t, "gateway/router.go",
		trimSourcePath("github.com/Better-Bridge/betterbridge/gateway/router.go"))
	assert.Equal(t, "/elsewhere/router.go", trimSourcePath("/elsewhere/router.go"))
}
