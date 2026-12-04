//go:build !noapi

package bridgemap

import (
	"github.com/Better-Bridge/betterbridge/bridge/api"
)

func init() { //nolint:gochecknoinits
	FullMap["api"] = api.New
}
