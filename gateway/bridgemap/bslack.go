//go:build !noslack

package bridgemap

import (
	bslack "github.com/Better-Bridge/betterbridge/bridge/slack"
)

func init() { //nolint:gochecknoinits
	FullMap["slack-legacy"] = bslack.NewLegacy
	FullMap["slack"] = bslack.New
	UserTypingSupport["slack"] = struct{}{}
	ReactionSupport["slack"] = struct{}{}
}
