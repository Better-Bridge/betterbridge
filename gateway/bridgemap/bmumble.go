//go:build !nomumble

package bridgemap

import (
	bmumble "github.com/Better-Bridge/betterbridge/bridge/mumble"
)

func init() {
	FullMap["mumble"] = bmumble.New
}
