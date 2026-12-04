//go:build !nomattermost

package bridgemap

import (
	bmattermost "github.com/Better-Bridge/betterbridge/bridge/mattermost"
)

func init() {
	FullMap["mattermost"] = bmattermost.New
	ReactionSupport["mattermost"] = struct{}{}
}
