package bslack

import (
	"io"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

const (
	testTopic = "foo bar"
	topicType = "topic"
)

func TestExtractTopicOrPurpose(t *testing.T) {
	testcases := map[string]struct {
		input          string
		wantChangeType string
		wantOutput     string
	}{
		"success - topic type":   {"@someone set channel topic: foo bar", topicType, testTopic},
		"success - purpose type": {"@someone set channel purpose: foo bar", "purpose", testTopic},
		"success - one line":     {"@someone set channel topic: foo bar", topicType, testTopic},
		"success - multi-line":   {"@someone set channel topic: foo\nbar", topicType, "foo\nbar"},
		"success - cleared":      {"@someone cleared channel topic", topicType, ""},
		"error - unhandled":      {"some unmatched message", "unknown", ""},
	}

	logger := logrus.New()
	logger.SetOutput(io.Discard)
	cfg := &bridge.Config{Bridge: &bridge.Bridge{Log: logrus.NewEntry(logger)}}

	b := newBridge(cfg)
	for name, tc := range testcases {
		gotChangeType, gotOutput := b.extractTopicOrPurpose(tc.input)

		assert.Equalf(t, tc.wantChangeType, gotChangeType, "This testcase failed: %s", name)
		assert.Equalf(t, tc.wantOutput, gotOutput, "This testcase failed: %s", name)
	}
}
