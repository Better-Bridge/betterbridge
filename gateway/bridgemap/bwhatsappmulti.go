//go:build !nowhatsappmulti

package bridgemap

import (
	bwhatsapp "github.com/Better-Bridge/betterbridge/bridge/whatsappmulti"
)

func init() { //nolint:gochecknoinits
	FullMap["whatsapp"] = bwhatsapp.New
	ReactionSupport["whatsapp"] = struct{}{}
}
