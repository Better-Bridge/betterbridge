//go:build !nonctalk

package bridgemap

import (
	btalk "github.com/Better-Bridge/betterbridge/bridge/nctalk"
)

func init() { //nolint:gochecknoinits
	FullMap["nctalk"] = btalk.New
}
