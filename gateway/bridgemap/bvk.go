//go:build !novk

package bridgemap

import (
	bvk "github.com/Better-Bridge/betterbridge/bridge/vk"
)

func init() { //nolint:gochecknoinits
	FullMap["vk"] = bvk.New
}
