//go:build !nodiscord

package bridgemap

import (
	bdiscord "github.com/Better-Bridge/betterbridge/bridge/discord"
)

func init() { //nolint:gochecknoinits
	FullMap["discord"] = bdiscord.New
	UserTypingSupport["discord"] = struct{}{}
	ReactionSupport["discord"] = struct{}{}
}
