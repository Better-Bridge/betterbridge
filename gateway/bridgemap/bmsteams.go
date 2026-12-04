//go:build !nomsteams

package bridgemap

import (
	bmsteams "github.com/Better-Bridge/betterbridge/bridge/msteams"
)

func init() {
	FullMap["msteams"] = bmsteams.New
}
