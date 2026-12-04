package bridgemap

import (
	"github.com/Better-Bridge/betterbridge/bridge"
)

var (
	FullMap             = map[string]bridge.Factory{}
	UserTypingSupport   = map[string]struct{}{}
	SanitizeNickSupport = map[string]struct{}{}
	ReactionSupport     = map[string]struct{}{}
)
