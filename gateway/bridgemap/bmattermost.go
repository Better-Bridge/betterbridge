//go:build !nomattermost

package bridgemap

import (
	bmattermost "github.com/Better-Bridge/betterbridge/bridge/mattermost"
)

func init() { //nolint:gochecknoinits
	FullMap["mattermost"] = bmattermost.New
	ReactionSupport["mattermost"] = struct{}{}
}
