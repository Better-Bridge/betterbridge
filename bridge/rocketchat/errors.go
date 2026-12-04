package brocketchat

import "errors"

var errNoConnectionMethod = errors.New("no connection method found. See that you have WebhookBindAddress, " +
	"WebhookURL or Login/Password/Server configured")
