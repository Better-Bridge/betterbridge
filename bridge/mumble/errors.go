package bmumble

import "errors"

var (
	errNotImplemented    = errors.New("not implemented")
	errOneChannelOnly    = errors.New("the Mumble bridge can only join a single channel")
	errChannelIDNotFound = errors.New("no channel with ID")
)
