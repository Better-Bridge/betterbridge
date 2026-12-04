//go:build !nomatrix

package bridgemap

import (
	bmatrix "github.com/Better-Bridge/betterbridge/bridge/matrix"
)

func init() {
	FullMap["matrix"] = bmatrix.New
	ReactionSupport["matrix"] = struct{}{}
}
