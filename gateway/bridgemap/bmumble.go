//go:build !nomumble

package bridgemap

import (
	bmumble "github.com/Better-Bridge/betterbridge/bridge/mumble"
)

func init() { //nolint:gochecknoinits
	FullMap["mumble"] = bmumble.New
}
