//go:build !nomastodon

package bridgemap

import (
	bmastodon "github.com/Better-Bridge/betterbridge/bridge/mastodon"
)

//nolint:gochecknoinits
func init() {
	FullMap["mastodon"] = bmastodon.New
}
