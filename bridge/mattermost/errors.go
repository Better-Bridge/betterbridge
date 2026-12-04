package bmattermost

import "errors"

var (
	errNoConnectionMethod = errors.New("no connection method found. See that you have WebhookBindAddress, " +
		"WebhookURL or Token/Login/Password/Server/Team configured")
	errChannelIDNotFound = errors.New("could not find channel ID for channel")
	errNotFileInfo       = errors.New("message attachment is not a file")
)
