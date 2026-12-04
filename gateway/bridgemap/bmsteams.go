//go:build !nomsteams

package bridgemap

import (
	bmsteams "github.com/Better-Bridge/betterbridge/bridge/msteams"
)

func init() { //nolint:gochecknoinits
	FullMap["msteams"] = bmsteams.New
}
