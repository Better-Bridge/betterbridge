//go:build !nosshchat

package bridgemap

import (
	bsshchat "github.com/Better-Bridge/betterbridge/bridge/sshchat"
)

func init() { //nolint:gochecknoinits
	FullMap["sshchat"] = bsshchat.New
}
