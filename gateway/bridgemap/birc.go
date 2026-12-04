//go:build !noirc

package bridgemap

import (
	birc "github.com/Better-Bridge/betterbridge/bridge/irc"
)

func init() {
	FullMap["irc"] = birc.New
	SanitizeNickSupport["irc"] = struct{}{}
}
