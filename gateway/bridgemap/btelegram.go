//go:build !notelegram

package bridgemap

import (
	btelegram "github.com/Better-Bridge/betterbridge/bridge/telegram"
)

func init() { //nolint:gochecknoinits
	FullMap["telegram"] = btelegram.New
	ReactionSupport["telegram"] = struct{}{}
}
