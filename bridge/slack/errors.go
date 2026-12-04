package bslack

import "errors"

var (
	errNoConnectionMethodLegacy = errors.New("no connection method found. See that you have WebhookBindAddress, " +
		"WebhookURL or Token configured")
	errNoConnectionMethod = errors.New("no connection method found: WebhookBindAddress, WebhookURL or Token need " +
		"to be configured")
	errChannelNotFound = errors.New("channel not found")
)
