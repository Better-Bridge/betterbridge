//go:build !noirc

package bridgemap

import (
	birc "github.com/Better-Bridge/betterbridge/bridge/irc"
)

func init() { //nolint:gochecknoinits
	FullMap["irc"] = birc.New
	SanitizeNickSupport["irc"] = struct{}{}
}
