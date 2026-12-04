//go:build !nodiscord

package bridgemap

import (
	bdiscord "github.com/Better-Bridge/betterbridge/bridge/discord"
)

func init() {
	FullMap["discord"] = bdiscord.New
	UserTypingSupport["discord"] = struct{}{}
	ReactionSupport["discord"] = struct{}{}
}
