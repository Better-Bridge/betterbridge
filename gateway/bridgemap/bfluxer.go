//go:build !nofluxer

package bridgemap

import (
	bfluxer "github.com/Better-Bridge/betterbridge/bridge/fluxer"
)

func init() { //nolint:gochecknoinits
	FullMap["fluxer"] = bfluxer.New
	ReactionSupport["fluxer"] = struct{}{}
}
