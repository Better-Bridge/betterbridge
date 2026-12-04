//go:build !nozulip

package bridgemap

import (
	bzulip "github.com/Better-Bridge/betterbridge/bridge/zulip"
)

func init() {
	FullMap["zulip"] = bzulip.New
}
