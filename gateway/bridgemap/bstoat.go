//go:build !nostoat

package bridgemap

import (
	bstoat "github.com/Better-Bridge/betterbridge/bridge/stoat"
)

func init() { //nolint:gochecknoinits
	FullMap["stoat"] = bstoat.New
	ReactionSupport["stoat"] = struct{}{}
}
