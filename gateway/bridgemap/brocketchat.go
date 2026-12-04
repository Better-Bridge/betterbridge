//go:build !norocketchat

package bridgemap

import (
	brocketchat "github.com/Better-Bridge/betterbridge/bridge/rocketchat"
)

func init() { //nolint:gochecknoinits
	FullMap["rocketchat"] = brocketchat.New
}
