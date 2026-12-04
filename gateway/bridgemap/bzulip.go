//go:build !nozulip

package bridgemap

import (
	bzulip "github.com/Better-Bridge/betterbridge/bridge/zulip"
)

func init() { //nolint:gochecknoinits
	FullMap["zulip"] = bzulip.New
}
