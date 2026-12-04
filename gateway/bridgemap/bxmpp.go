//go:build !noxmpp

package bridgemap

import (
	bxmpp "github.com/Better-Bridge/betterbridge/bridge/xmpp"
)

func init() {
	FullMap["xmpp"] = bxmpp.New
}
