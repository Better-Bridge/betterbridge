//go:build !noxmpp

package bridgemap

import (
	bxmpp "github.com/Better-Bridge/betterbridge/bridge/xmpp"
)

func init() { //nolint:gochecknoinits
	FullMap["xmpp"] = bxmpp.New
}
