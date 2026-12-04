//go:build !nomatrix

package bridgemap

import (
	bmatrix "github.com/Better-Bridge/betterbridge/bridge/matrix"
)

func init() { //nolint:gochecknoinits
	FullMap["matrix"] = bmatrix.New
	ReactionSupport["matrix"] = struct{}{}
}
