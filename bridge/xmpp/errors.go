package bxmpp

import "errors"

var (
	errNotConnected = errors.New("bridge not connected, dropping message")
	errJidNoAt      = errors.New("the Jid doesn't contain an @")
)
