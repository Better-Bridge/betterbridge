//go:build !nosshchat

package bridgemap

import (
	bsshchat "github.com/Better-Bridge/betterbridge/bridge/sshchat"
)

func init() {
	FullMap["sshchat"] = bsshchat.New
}
