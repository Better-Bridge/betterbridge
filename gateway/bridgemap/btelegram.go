//go:build !notelegram

package bridgemap

import (
	btelegram "github.com/Better-Bridge/betterbridge/bridge/telegram"
)

func init() {
	FullMap["telegram"] = btelegram.New
	ReactionSupport["telegram"] = struct{}{}
}
