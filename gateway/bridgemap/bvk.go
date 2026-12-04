//go:build !novk

package bridgemap

import (
	bvk "github.com/Better-Bridge/betterbridge/bridge/vk"
)

func init() {
	FullMap["vk"] = bvk.New
}
