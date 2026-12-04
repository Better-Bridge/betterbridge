package bmattermost

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/bridge/helper"
	"github.com/Better-Bridge/betterbridge/matterhook"
	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/matterbridge/matterclient"
	"github.com/rs/xid"
)

type Bmattermost struct {
	*bridge.Config

	mh             *matterhook.Client
	mc             *matterclient.Client
	v6             bool
	uuid           string
	TeamID         string
	avatarMap      map[string]string
	channelsMutex  sync.RWMutex
	channelInfoMap map[string]*config.ChannelInfo
	postTexts      *lru.Cache[string, string]
}

const mattermostPlugin = "mattermost.plugin"

func New(cfg *bridge.Config) bridge.Bridger {
	b := &Bmattermost{
		Config:         cfg,
		avatarMap:      make(map[string]string),
		channelInfoMap: make(map[string]*config.ChannelInfo),
	}

	b.v6 = b.GetBool("v6")
	b.uuid = xid.New().String()
	b.postTexts, _ = lru.New[string, string](5000)

	return b
}

func (b *Bmattermost) Command(cmd string) string {
	return ""
}

func (b *Bmattermost) Connect() error {
	if b.Account == mattermostPlugin {
		return nil
	}

	if version := b.getVersion(); strings.HasPrefix(version, "6.") || strings.HasPrefix(version, "7.") {
		b.v6 = true
	}

	connect := b.connectMethod()
	if connect == nil {
		return errNoConnectionMethod
	}

	err := connect()
	if err != nil {
		return err
	}

	go b.handleMatter()

	return nil
}

func (b *Bmattermost) Disconnect() error {
	return nil
}

func (b *Bmattermost) JoinChannel(channel config.ChannelInfo) error {
	if b.Account == mattermostPlugin {
		return nil
	}

	b.channelsMutex.Lock()
	b.channelInfoMap[channel.ID] = &channel
	b.channelsMutex.Unlock()

	// we can only join channels using the API
	if b.GetString("WebhookURL") == "" && b.GetString("WebhookBindAddress") == "" {
		id := b.getChannelID(channel.Name)
		if id == "" {
			return fmt.Errorf("%w %s", errChannelIDNotFound, channel.Name)
		}

		return b.mc.JoinChannel(id)
	}

	return nil
}

func (b *Bmattermost) Send(msg config.Message) (string, error) {
	if b.Account == mattermostPlugin {
		return "", nil
	}

	b.Log.Debugf("=> Receiving %#v", msg)

	// Make a action /me of the message
	if msg.Event == config.EventUserAction {
		msg.Text = "*" + msg.Text + "*"
	}

	// map the file SHA to our user (caches the avatar)
	if msg.Event == config.EventAvatarDownload {
		return b.cacheAvatar(&msg)
	}

	if msg.IsReaction() {
		// Webhooks can't react.
		if b.mc == nil {
			return "", nil
		}

		return "", b.sendReaction(&msg)
	}

	// Use webhook to send the message
	if b.GetString("WebhookURL") != "" {
		return b.sendWebhook(msg)
	}

	// Delete message
	if msg.Event == config.EventMsgDelete {
		if msg.ID == "" {
			return "", nil
		}

		return msg.ID, b.mc.DeleteMessage(msg.ID)
	}

	// Handle prefix hint for unthreaded messages.
	if msg.ParentNotFound() {
		msg.ParentID = ""
		msg.Text = "[thread]: " + msg.Text
	}

	// we only can reply to the root of the thread, not to a specific ID (like discord for example does)
	if msg.ParentID != "" {
		msg.ParentID = b.threadRoot(msg.ParentID)
	}

	// Upload a file if it exists
	if msg.Extra != nil {
		b.sendExtraNotices(&msg)

		if len(msg.Extra["file"]) > 0 {
			return b.handleUploadFile(&msg)
		}
	}

	// Prepend nick if configured
	if b.GetBool("PrefixMessagesWithNick") {
		msg.Text = msg.Username + msg.Text
	}

	// Edit message if we have an ID
	if msg.ID != "" {
		return b.mc.EditMessage(msg.ID, msg.Text)
	}

	// Post normal message
	return b.mc.PostMessage(b.getChannelID(msg.Channel), msg.Text, msg.ParentID)
}

// connectMethod returns the connect function for the configured connection method, in
// order of preference, or nil when none is configured.
func (b *Bmattermost) connectMethod() func() error {
	switch {
	case b.GetString("WebhookBindAddress") != "":
		return b.doConnectWebhookBind
	case b.GetString("WebhookURL") != "":
		return b.doConnectWebhookURL
	case b.GetString("Token") != "":
		return func() error {
			b.Log.Info("Connecting using token (sending and receiving)")

			return b.apiLogin()
		}
	case b.GetString("Login") != "":
		return func() error {
			b.Log.Info("Connecting using login/password (sending and receiving)")
			b.Log.Infof("Using mattermost v6 methods: %t", b.v6)

			return b.apiLogin()
		}
	}

	return nil
}

// threadRoot returns the root of the thread parentID is in: Mattermost can only reply to
// the root of a thread, not to a specific post.
func (b *Bmattermost) threadRoot(parentID string) string {
	post, _, err := b.mc.Client.GetPost(context.TODO(), parentID, "")
	if err != nil {
		b.Log.Errorf("getting post %s failed: %s", parentID, err)
	}

	if post != nil && post.RootId != "" {
		return post.RootId
	}

	return parentID
}

// sendExtraNotices posts the notices for msg.Extra, such as files that were too big to download.
func (b *Bmattermost) sendExtraNotices(msg *config.Message) {
	for _, rmsg := range helper.HandleExtra(msg, b.General) {
		_, err := b.mc.PostMessage(b.getChannelID(rmsg.Channel), rmsg.Username+rmsg.Text, msg.ParentID)
		if err != nil {
			b.Log.Errorf("PostMessage failed: %s", err)
		}
	}
}
