package brocketchat

import (
	"strings"
	"sync"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/bridge/helper"
	"github.com/Better-Bridge/betterbridge/hook/rockethook"
	"github.com/Better-Bridge/betterbridge/matterhook"
	lru "github.com/hashicorp/golang-lru/v2"
	// Library even upstream no longer actively maintained, should be replaced:
	"github.com/matterbridge/Rocket.Chat.Go.SDK/models"
	"github.com/matterbridge/Rocket.Chat.Go.SDK/realtime"
	"github.com/matterbridge/Rocket.Chat.Go.SDK/rest"
)

type Brocketchat struct {
	*bridge.Config
	sync.RWMutex

	mh          *matterhook.Client
	rh          *rockethook.Client
	c           *realtime.Client
	r           *rest.Client
	cache       *lru.Cache[string, bool]
	messageChan chan models.Message
	channelMap  map[string]string
	user        *models.User
}

const (
	sUserJoined       = "uj"
	sUserLeft         = "ul"
	sRoomChangedTopic = "room_changed_topic"
)

func New(cfg *bridge.Config) bridge.Bridger {
	newCache, err := lru.New[string, bool](100)
	if err != nil {
		cfg.Log.Fatalf("Could not create LRU cache for rocketchat bridge: %v", err)
	}

	b := &Brocketchat{
		Config:      cfg,
		messageChan: make(chan models.Message),
		channelMap:  make(map[string]string),
		cache:       newCache,
	}
	b.Log.Debugf("enabling rocketchat")

	return b
}

func (b *Brocketchat) Command(cmd string) string {
	return ""
}

func (b *Brocketchat) Connect() error {
	if b.GetString("WebhookBindAddress") != "" {
		err := b.doConnectWebhookBind()
		if err != nil {
			return err
		}

		go b.handleRocket()

		return nil
	}

	switch {
	case b.GetString("WebhookURL") != "":
		err := b.doConnectWebhookURL()
		if err != nil {
			return err
		}

		go b.handleRocket()

		return nil
	case b.GetString("Login") != "":
		b.Log.Info("Connecting using login/password (sending and receiving)")

		err := b.apiLogin()
		if err != nil {
			return err
		}

		go b.handleRocket()
	}

	if b.GetString("WebhookBindAddress") == "" && b.GetString("WebhookURL") == "" &&
		b.GetString("Login") == "" {
		return errNoConnectionMethod
	}

	return nil
}

func (b *Brocketchat) Disconnect() error {
	return nil
}

func (b *Brocketchat) JoinChannel(channel config.ChannelInfo) error {
	if b.c == nil {
		return nil
	}

	id, err := b.c.GetChannelId(strings.TrimPrefix(channel.Name, "#"))
	if err != nil {
		return err
	}

	b.Lock()
	b.channelMap[id] = channel.Name
	b.Unlock()

	mychannel := &models.Channel{ID: id, Name: strings.TrimPrefix(channel.Name, "#")}

	err = b.c.JoinChannel(id)
	if err != nil {
		return err
	}

	err = b.c.SubscribeToMessageStream(mychannel, b.messageChan)
	if err != nil {
		return err
	}

	return nil
}

func (b *Brocketchat) Send(msg config.Message) (string, error) {
	// strip the # if people has set this
	msg.Channel = strings.TrimPrefix(msg.Channel, "#")
	channelID := b.getChannelID(msg.Channel)

	// Make a action /me of the message
	if msg.Event == config.EventUserAction {
		msg.Text = "_" + msg.Text + "_"
	}

	// Delete message
	if msg.Event == config.EventMsgDelete {
		if msg.ID == "" {
			return "", nil
		}

		return msg.ID, b.c.DeleteMessage(&models.Message{ID: msg.ID})
	}

	// Use webhook to send the message
	if b.GetString("WebhookURL") != "" {
		return "", b.sendWebhook(&msg)
	}

	// Prepend nick if configured
	if b.GetBool("PrefixMessagesWithNick") {
		msg.Text = msg.Username + msg.Text
	}

	// Edit message if we have an ID
	if msg.ID != "" {
		return msg.ID, b.c.EditMessage(&models.Message{ID: msg.ID, Msg: msg.Text, RoomID: b.getChannelID(msg.Channel)})
	}

	// Upload a file if it exists
	if msg.Extra != nil {
		for _, smsg := range b.extraMessages(&msg) {
			_, err := b.c.SendMessage(smsg)
			if err != nil {
				b.Log.Errorf("SendMessage failed: %s", err)
			}
		}

		if len(msg.Extra["file"]) > 0 {
			return "", b.handleUploadFile(&msg)
		}
	}

	smsg := &models.Message{
		RoomID: channelID,
		Msg:    msg.Text,
		PostMessage: models.PostMessage{
			Avatar: msg.Avatar,
			Alias:  msg.Username,
		},
	}

	rmsg, err := b.c.SendMessage(smsg)
	if rmsg == nil {
		return "", err
	}

	return rmsg.ID, err
}

// extraMessages builds the notices for msg.Extra, such as files that were too big to download.
func (b *Brocketchat) extraMessages(msg *config.Message) []*models.Message {
	var smsgs []*models.Message

	for _, rmsg := range helper.HandleExtra(msg, b.General) {
		smsgs = append(smsgs, &models.Message{
			RoomID: b.getChannelID(strings.TrimPrefix(rmsg.Channel, "#")),
			Msg:    rmsg.Username + rmsg.Text,
			PostMessage: models.PostMessage{
				Avatar: rmsg.Avatar,
				Alias:  rmsg.Username,
			},
		})
	}

	return smsgs
}
