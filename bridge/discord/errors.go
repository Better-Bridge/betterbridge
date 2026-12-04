package bdiscord

import "errors"

var (
	errMultipleServers   = errors.New("found multiple Discord servers with the same name")
	errServerNotFound    = errors.New("could not find Discord server")
	errWebhookURLRemoved = errors.New("use of removed WebhookURL setting")
	errBadWebhookURL     = errors.New("failed to parse WebhookURL")
	errChannelIDNotFound = errors.New("could not find channelID for")
	errFileNotFound      = errors.New("file not found")
	errMemberNotFound    = errors.New("couldn't find guild member with nick")
)
