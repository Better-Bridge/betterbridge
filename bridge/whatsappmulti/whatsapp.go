package bwhatsapp

import (
	"context"
	"errors"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"time"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/bridge/helper"
	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/mdp/qrterminal"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	waLog "go.mau.fi/whatsmeow/util/log"

	_ "modernc.org/sqlite" // needed for sqlite
)

const (
	// Account config parameters
	cfgNumber = "Number"
)

// Bwhatsapp Bridge structure keeping all the information needed for relying
type Bwhatsapp struct {
	*bridge.Config

	startedAt    time.Time
	wc           *whatsmeow.Client
	contacts     map[types.JID]types.ContactInfo
	users        map[string]types.ContactInfo
	userAvatars  map[string]string
	joinedGroups []*types.GroupInfo
	reactions    *lru.Cache[string, string]
	botReactions *helper.SingleReaction
}

type Replyable struct {
	MessageID types.MessageID
	Sender    types.JID
}

// New Create a new WhatsApp bridge. This will be called for each [whatsapp.<server>] entry you have in the config file
func New(cfg *bridge.Config) bridge.Bridger {
	number := cfg.GetString(cfgNumber)

	if number == "" {
		cfg.Log.Fatalf("Missing configuration for WhatsApp bridge: Number")
	}

	b := &Bwhatsapp{
		Config: cfg,

		users:        make(map[string]types.ContactInfo),
		userAvatars:  make(map[string]string),
		botReactions: helper.NewSingleReaction(5000),
	}

	b.reactions, _ = lru.New[string, string](5000)

	return b
}

// Connect to WhatsApp. Required implementation of the Bridger interface
func (b *Bwhatsapp) Connect() error {
	device, err := b.getDevice()
	if err != nil {
		return err
	}

	number := b.GetString(cfgNumber)
	if number == "" {
		return errNoNumber
	}

	b.Log.Debugln("Connecting to WhatsApp..")

	b.wc = whatsmeow.NewClient(device, waLog.Stdout("Client", "INFO", true))
	b.wc.AddEventHandler(b.eventHandler)

	err = b.login()
	if err != nil {
		return err
	}

	b.Log.Infoln("WhatsApp connection successful")

	b.contacts, err = b.wc.Store.Contacts.GetAllContacts(context.Background())
	if err != nil {
		return fmt.Errorf("failed to get contacts: %w", err)
	}

	b.joinedGroups, err = b.wc.GetJoinedGroups(context.Background())
	if err != nil {
		return fmt.Errorf("failed to get list of joined groups: %w", err)
	}

	b.startedAt = time.Now()

	b.mapUsers()
	b.loadAvatars()

	return nil
}

// Disconnect is called while reconnecting to the bridge
// Required implementation of the Bridger interface
func (b *Bwhatsapp) Disconnect() error {
	b.wc.Disconnect()

	return nil
}

// JoinChannel Join a WhatsApp group specified in gateway config as channel='number-id@g.us' or channel='Channel name'
// Required implementation of the Bridger interface
// https://github.com/42wim/matterbridge/blob/2cfd880cdb0df29771bf8f31df8d990ab897889d/bridge/bridge.go#L11-L16
func (b *Bwhatsapp) JoinChannel(channel config.ChannelInfo) error {
	byJid := isGroupJid(channel.Name)

	// verify if we are member of the given group
	if byJid {
		gJID, err := types.ParseJID(channel.Name)
		if err != nil {
			return err
		}

		for _, group := range b.joinedGroups {
			if group.JID == gJID {
				return nil
			}
		}
	}

	foundGroups := []string{}

	for _, group := range b.joinedGroups {
		if group.Name == channel.Name {
			foundGroups = append(foundGroups, group.Name)
		}
	}

	switch len(foundGroups) {
	case 0:
		// didn't match any group - print out possibilites
		for _, group := range b.joinedGroups {
			b.Log.Infof("%s %s", group.JID, group.Name)
		}

		return fmt.Errorf("%w '%s'", errGroupByName, channel.Name)
	case 1:
		return fmt.Errorf("%w. Please configure gateway with channel=\"%v\" instead of channel=\"%v\"",
			errGroupNameChanges, foundGroups[0], channel.Name)
	default:
		return fmt.Errorf("%w: '%s'. Please specify one of JIDs as channel name: %v",
			errGroupAmbiguous, channel.Name, foundGroups)
	}
}

// PostDocumentMessage posts a document message from the bridge to WhatsApp.
func (b *Bwhatsapp) PostDocumentMessage(msg config.Message, filetype string) (string, error) {
	groupJID, _ := types.ParseJID(msg.Channel)

	fi, resp, ctx, err := b.uploadAttachment(&msg, whatsmeow.MediaDocument)
	if err != nil {
		return "", err
	}

	caption := msg.Username + fi.Comment

	// Post document message
	var message waE2E.Message

	message.DocumentMessage = &waE2E.DocumentMessage{
		Title:         &fi.Name,
		FileName:      &fi.Name,
		Mimetype:      &filetype,
		Caption:       &caption,
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    new(resp.FileLength),
		URL:           &resp.URL,
		DirectPath:    &resp.DirectPath,
		ContextInfo:   ctx,
	}

	b.Log.Debugf("=> Sending %#v as a document", msg)

	ID := b.wc.GenerateMessageID()
	_, err = b.wc.SendMessage(context.TODO(), groupJID, &message, whatsmeow.SendRequestExtra{ID: ID})

	return ID, err
}

// PostImageMessage posts an image message from the bridge to WhatsApp.
// It handles, for sure, image/jpeg, image/png and image/gif MIME types.
func (b *Bwhatsapp) PostImageMessage(msg config.Message, filetype string) (string, error) {
	fi, resp, ctx, err := b.uploadAttachment(&msg, whatsmeow.MediaImage)
	if err != nil {
		return "", err
	}

	caption := msg.Username + fi.Comment

	var message waE2E.Message

	message.ImageMessage = &waE2E.ImageMessage{
		Mimetype:      &filetype,
		Caption:       &caption,
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    new(resp.FileLength),
		URL:           &resp.URL,
		DirectPath:    &resp.DirectPath,
		ContextInfo:   ctx,
	}

	b.Log.Debugf("=> Sending %#v as an image", msg)

	return b.sendMessage(msg, &message)
}

// PostVideoMessage posts a video message from the bridge to WhatsApp.
func (b *Bwhatsapp) PostVideoMessage(msg config.Message, filetype string) (string, error) {
	fi, resp, ctx, err := b.uploadAttachment(&msg, whatsmeow.MediaVideo)
	if err != nil {
		return "", err
	}

	caption := msg.Username + fi.Comment

	var message waE2E.Message

	message.VideoMessage = &waE2E.VideoMessage{
		Mimetype:      &filetype,
		Caption:       &caption,
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    new(resp.FileLength),
		URL:           &resp.URL,
		DirectPath:    &resp.DirectPath,
		ContextInfo:   ctx,
	}

	b.Log.Debugf("=> Sending %#v as a video", msg)

	return b.sendMessage(msg, &message)
}

// PostAudioMessage posts audio inline, followed by its caption.
func (b *Bwhatsapp) PostAudioMessage(msg config.Message, filetype string) (string, error) {
	groupJID, _ := types.ParseJID(msg.Channel)

	fi, resp, ctx, err := b.uploadAttachment(&msg, whatsmeow.MediaAudio)
	if err != nil {
		return "", err
	}

	var message waE2E.Message

	message.AudioMessage = &waE2E.AudioMessage{
		Mimetype:      &filetype,
		MediaKey:      resp.MediaKey,
		FileEncSHA256: resp.FileEncSHA256,
		FileSHA256:    resp.FileSHA256,
		FileLength:    new(resp.FileLength),
		URL:           &resp.URL,
		DirectPath:    &resp.DirectPath,
		ContextInfo:   ctx,
	}

	b.Log.Debugf("=> Sending %#v as audio", msg)

	ID, err := b.sendMessage(msg, &message)
	if err != nil {
		return "", err
	}

	var captionMessage waE2E.Message

	caption := msg.Username + fi.Comment + "\u2B06" // the char on the end is upwards arrow emoji
	captionMessage.Conversation = &caption

	captionID := b.wc.GenerateMessageID()
	_, err = b.wc.SendMessage(context.TODO(), groupJID, &captionMessage, whatsmeow.SendRequestExtra{ID: captionID})

	return ID, err
}

// Send a message from the bridge to WhatsApp
func (b *Bwhatsapp) Send(msg config.Message) (string, error) {
	groupJID, _ := types.ParseJID(msg.Channel)

	if msg.IsReaction() {
		target, err := b.parseMessageID(msg.ID)
		if err != nil {
			return "", err
		}

		return "", b.sendReaction(&msg, target)
	}

	extendedMsgID, _ := b.parseMessageID(msg.ID)
	msg.ID = extendedMsgID.MessageID

	b.Log.Debugf("=> Receiving %#v", msg)

	// Delete message
	if msg.Event == config.EventMsgDelete {
		if msg.ID == "" {
			// No message ID in case action is executed on a message sent before the bridge was started
			// and then the bridge cache doesn't have this message ID mapped
			return "", nil
		}

		_, err := b.wc.SendMessage(context.Background(), groupJID, b.wc.BuildRevoke(groupJID, types.EmptyJID, msg.ID))

		return "", err
	}

	// Edit message
	if msg.ID != "" {
		b.Log.Debugf("updating message with id %s", msg.ID)

		if b.GetString("editsuffix") != "" {
			msg.Text += b.GetString("EditSuffix")
		} else {
			msg.Text += " (edited)"
		}
	}

	if len(msg.Extra["file"]) > 0 {
		return b.sendFile(msg)
	}

	return b.sendText(msg)
}

// login connects the client, and pairs it by QR code first when it has no session yet.
func (b *Bwhatsapp) login() error {
	firstlogin := b.wc.Store.ID == nil

	var qrChan <-chan whatsmeow.QRChannelItem

	if firstlogin {
		var err error

		qrChan, err = b.wc.GetQRChannel(context.Background())
		if err != nil && !errors.Is(err, whatsmeow.ErrQRStoreContainsID) {
			return fmt.Errorf("failed to get QR channel: %w", err)
		}
	}

	err := b.wc.Connect()
	if err != nil {
		return fmt.Errorf("failed to connect to WhatsApp: %w", err)
	}

	if b.wc.Store.ID == nil {
		for evt := range qrChan {
			if evt.Event == "code" {
				qrterminal.GenerateHalfBlock(evt.Code, qrterminal.L, os.Stdout)
			} else {
				b.Log.Infof("QR channel result: %s", evt.Event)
			}
		}
	}

	if !firstlogin {
		return nil
	}

	// disconnect and reconnect on our first login/pairing
	// for some reason the GetJoinedGroups in JoinChannel doesn't work on first login
	b.wc.Disconnect()
	time.Sleep(time.Second)

	err = b.wc.Connect()
	if err != nil {
		return fmt.Errorf("failed to connect to WhatsApp: %w", err)
	}

	return nil
}

// mapUsers indexes the contacts that are users, not groups or the status broadcast.
func (b *Bwhatsapp) mapUsers() {
	for id, contact := range b.contacts {
		if !isGroupJid(id.String()) && id.String() != "status@broadcast" {
			b.users[id.String()] = contact
		}
	}
}

// loadAvatars fetches the profile photo URL of every user.
func (b *Bwhatsapp) loadAvatars() {
	b.Log.Info("Getting user avatars..")

	for jid := range b.users {
		info, err := b.GetProfilePicThumb(jid)
		if err != nil {
			b.Log.Warnf("Could not get profile photo of %s: %v", jid, err)
			continue
		}

		b.Lock()
		if info != nil {
			b.userAvatars[jid] = info.URL
		}
		b.Unlock()
	}

	b.Log.Info("Finished getting avatars..")
}

// sendFile sends the message's first file as the kind of WhatsApp message its type fits.
func (b *Bwhatsapp) sendFile(msg config.Message) (string, error) {
	fi, isFile := msg.Extra["file"][0].(config.FileInfo)
	if !isFile {
		return "", errNotFileInfo
	}

	filetype := mime.TypeByExtension(filepath.Ext(fi.Name))

	b.Log.Debugf("Extra file is %#v", filetype)

	// TODO: add different types
	// TODO: add webp conversion
	switch filetype {
	case "image/jpeg", "image/png", "image/gif":
		return b.PostImageMessage(msg, filetype)
	case "video/mp4", "video/3gpp": // TODO: Check if codecs are supported by WA
		return b.PostVideoMessage(msg, filetype)
	case "audio/ogg":
		return b.PostAudioMessage(msg, "audio/ogg; codecs=opus") // TODO: Detect if it is actually OPUS
	case "audio/aac", "audio/mp4", "audio/amr", "audio/mpeg":
		return b.PostAudioMessage(msg, filetype)
	default:
		return b.PostDocumentMessage(msg, filetype)
	}
}

// sendText sends the message's text, as a reply when its parent is known.
func (b *Bwhatsapp) sendText(msg config.Message) (string, error) {
	text := msg.Username + msg.Text

	if msg.ParentID != "" {
		replyContext, err := b.getNewReplyContext(msg.ParentID)
		if err == nil {
			return b.sendMessage(msg, &waE2E.Message{
				ExtendedTextMessage: &waE2E.ExtendedTextMessage{
					Text:        &text,
					ContextInfo: replyContext,
				},
			})
		}
	}

	return b.sendMessage(msg, &waE2E.Message{Conversation: &text})
}

// uploadAttachment uploads the message's first file as mediaType and returns the file,
// the upload result and the reply context for the message.
func (b *Bwhatsapp) uploadAttachment(msg *config.Message, mediaType whatsmeow.MediaType) (
	config.FileInfo, whatsmeow.UploadResponse, *waE2E.ContextInfo, error,
) {
	fi, isFile := msg.Extra["file"][0].(config.FileInfo)
	if !isFile {
		return config.FileInfo{}, whatsmeow.UploadResponse{}, nil, errNotFileInfo
	}

	resp, err := b.wc.Upload(context.Background(), *fi.Data, mediaType)
	if err != nil {
		return fi, resp, nil, err
	}

	var ctx *waE2E.ContextInfo
	if msg.ParentID != "" {
		ctx, _ = b.getNewReplyContext(msg.ParentID)
	}

	return fi, resp, ctx, nil
}

func (b *Bwhatsapp) sendMessage(rmsg config.Message, message *waE2E.Message) (string, error) {
	groupJID, _ := types.ParseJID(rmsg.Channel)
	ID := b.wc.GenerateMessageID()

	_, err := b.wc.SendMessage(context.Background(), groupJID, message, whatsmeow.SendRequestExtra{ID: ID})

	return getMessageIdFormat(*b.wc.Store.ID, ID), err
}
