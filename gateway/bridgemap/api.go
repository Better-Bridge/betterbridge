//go:build !noapi

package bridgemap

import (
	"github.com/Better-Bridge/betterbridge/bridge/api"
)

func init() {
	FullMap["api"] = api.New
}
