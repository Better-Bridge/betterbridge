//go:build !norocketchat

package bridgemap

import (
	brocketchat "github.com/Better-Bridge/betterbridge/bridge/rocketchat"
)

func init() {
	FullMap["rocketchat"] = brocketchat.New
}
