package bslack

import (
	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/matterhook"
	"github.com/slack-go/slack"
)

type BLegacy struct {
	*Bslack
}

func NewLegacy(cfg *bridge.Config) bridge.Bridger {
	b := &BLegacy{Bslack: newBridge(cfg)}
	b.legacy = true

	return b
}

func (b *BLegacy) Connect() error {
	b.RLock()
	defer b.RUnlock()

	switch {
	case b.GetString(incomingWebhookConfig) != "":
		b.connectIncomingWebhook()
	case b.GetString(outgoingWebhookConfig) != "":
		b.connectOutgoingWebhook()
	case b.GetString(tokenConfig) != "":
		b.Log.Info("Connecting using token (sending and receiving)")
		b.connectRTM()
	default:
		return errNoConnectionMethodLegacy
	}

	return nil
}

// connectIncomingWebhook receives through the webhook server on WebhookBindAddress, and
// sends through WebhookURL or the token.
func (b *BLegacy) connectIncomingWebhook() {
	switch {
	case b.GetString(outgoingWebhookConfig) != "":
		b.Log.Info("Connecting using webhookurl (sending) and webhookbindaddress (receiving)")
	case b.GetString(tokenConfig) != "":
		b.Log.Info("Connecting using token (sending)")
		b.newClient()

		b.rtm = b.sc.NewRTM()
		go b.rtm.ManageConnection()

		b.Log.Info("Connecting using webhookbindaddress (receiving)")
	default:
		b.Log.Info("Connecting using webhookbindaddress (receiving)")
	}

	b.mh = matterhook.New(b.GetString(outgoingWebhookConfig), matterhook.Config{
		InsecureSkipVerify: b.GetBool(skipTLSConfig),
		BindAddress:        b.GetString(incomingWebhookConfig),
	})

	go b.handleSlack()
}

// connectOutgoingWebhook sends through WebhookURL, and receives through RTM when a token
// is set.
func (b *BLegacy) connectOutgoingWebhook() {
	b.Log.Info("Connecting using webhookurl (sending)")

	b.mh = matterhook.New(b.GetString(outgoingWebhookConfig), matterhook.Config{
		InsecureSkipVerify: b.GetBool(skipTLSConfig),
		DisableServer:      true,
	})

	if b.GetString(tokenConfig) != "" {
		b.Log.Info("Connecting using token (receiving)")
		b.connectRTM()
	}
}

// connectRTM connects to Slack's RTM API with the token and starts receiving.
func (b *BLegacy) connectRTM() {
	b.newClient()

	b.rtm = b.sc.NewRTM()
	go b.rtm.ManageConnection()
	go b.handleSlack()
}

// newClient creates the Slack API client for the token, and the channel and user lists
// that use it.
func (b *BLegacy) newClient() {
	options := append([]slack.Option{slack.OptionDebug(b.GetBool("debug"))}, b.clientOptions...)

	b.sc = slack.New(b.GetString(tokenConfig), options...)
	b.channels = newChannelManager(b.Log, b.sc)
	b.users = newUserManager(b.Log, b.sc)
}
