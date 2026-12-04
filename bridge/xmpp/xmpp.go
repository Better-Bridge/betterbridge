package bxmpp

import (
	"crypto/tls"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/Better-Bridge/betterbridge/bridge"
	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/Better-Bridge/betterbridge/bridge/helper"
	"github.com/jpillora/backoff"
	"github.com/rs/xid"
	"github.com/xmppo/go-xmpp"
)

// UploadBufferEntry is data stored between requesting an upload,
// and actually performing the upload.
type UploadBufferEntry struct {
	FileInfo    *config.FileInfo // Data received from other bridges
	Mime        string           // Mimetype for the file upload
	Description string           // Raw comment without authorship
	Text        string           // Computed comment (including authorship) for the upload
	To          string           // Room to send the upload announcement once completed
}

type Bxmpp struct {
	*bridge.Config
	sync.RWMutex

	startTime time.Time
	xc        *xmpp.Client
	xmppMap   map[string]string
	connected bool

	avatarAvailability map[string]bool
	avatarMap          map[string]string

	// The account's HTTP [upload component](https://xmpp.org/extensions/xep-0363.html#disco)
	// is discovered in steps commented HTTP_UPLOAD_DISCO.
	httpUploadComponent string
	// The max attachment size is discovered in the last step of HTTP_UPLOAD_DISCO.
	httpUploadMaxSize int64
	// Files are stored in this buffer so we can perform the uploads asynchronously
	// without blocking the main thread:
	//
	// - request an upload slot and store the file in the buffer (HTTP_UPLOAD_SLOT step 1)
	// - (matterbridge processes other messages)
	// - receive the upload slot and perform the HTTP upload (HTTP_UPLOAD_SLOT step 2)
	// - (matterbridge processes other messages)
	// - receive upload confirmation and post the OOB URL (HTTP_UPLOAD_SLOT step 3)
	//
	// Note that in most cases, remote bridges will provide an attachment URL, no file
	// will actually be uploaded on XMPP side, and this buffer will be untouched.
	httpUploadBuffer map[string]*UploadBufferEntry
}

func New(cfg *bridge.Config) bridge.Bridger {
	return &Bxmpp{
		Config:             cfg,
		xmppMap:            make(map[string]string),
		avatarAvailability: make(map[string]bool),
		avatarMap:          make(map[string]string),
		httpUploadBuffer:   make(map[string]*UploadBufferEntry),
	}
}

func (b *Bxmpp) Connect() error {
	if b.GetString("WebhookURL") != "" {
		b.Log.Fatalf("Slack-compatible WebhookURL has been deprecated. See docs/protocols/xmpp/settings.md")
	}

	b.Log.Infof("Connecting %s", b.GetString("Server"))

	err := b.createXMPP()
	if err != nil {
		b.Log.Debugf("%#v", err)
		return err
	}

	b.Log.Info("Connection succeeded")
	go b.manageConnection()

	return nil
}

func (b *Bxmpp) Connected() bool {
	b.RLock()
	conn := b.connected
	b.RUnlock()

	return conn
}

func (b *Bxmpp) Disconnect() error {
	return nil
}

func (b *Bxmpp) JoinChannel(channel config.ChannelInfo) error {
	if channel.Options.Key != "" {
		b.Log.Debugf("using key %s for channel %s", channel.Options.Key, channel.Name)

		_, err := b.xc.JoinProtectedMUC(channel.Name+"@"+b.GetString("Muc"), b.GetString("Nick"), channel.Options.Key,
			xmpp.NoHistory, 0, nil)
		if err != nil {
			b.Log.Errorf("Joining %s failed: %s", channel.Name, err)
		}

		return nil
	}

	_, err := b.xc.JoinMUCNoHistory(channel.Name+"@"+b.GetString("Muc"), b.GetString("Nick"))
	if err != nil {
		b.Log.Errorf("Joining %s failed: %s", channel.Name, err)
	}

	return nil
}

func (b *Bxmpp) Send(msg config.Message) (string, error) {
	// should be fixed by using a cache instead of dropping
	if !b.Connected() {
		return "", fmt.Errorf("%w: bridge %s, message %#v", errNotConnected, b.Account, msg)
	}
	// ignore delete messages
	if msg.Event == config.EventMsgDelete {
		return "", nil
	}

	b.Log.Debugf("=> Receiving %#v", msg)

	if msg.Event == config.EventAvatarDownload {
		b.cacheAvatar(&msg)

		return "", nil
	}

	// Make a action /me of the message, prepend the username with it.
	// https://xmpp.org/extensions/xep-0245.html
	if msg.Event == config.EventUserAction {
		msg.Username = "/me " + msg.Username
	}

	// Upload a file (in XMPP case send the upload URL because XMPP has no native upload support).
	var err error

	if msg.Extra != nil {
		// HandleExtra will produce error messages to be printed in the chat
		// when the attachments are too big.
		for _, rmsg := range helper.HandleExtra(&msg, b.General) {
			b.Log.Debugf("=> Sending attachement message %#v", rmsg)

			_, err = b.xc.Send(xmpp.Chat{
				Type:   groupchatType,
				Remote: rmsg.Channel + "@" + b.GetString("Muc"),
				Text:   rmsg.Username + rmsg.Text,
			})
			if err != nil {
				b.Log.WithError(err).Error("Unable to send message with share URL.")
			}
		}

		if len(msg.Extra["file"]) > 0 {
			b.handleUploadFile(&msg)
			return "", nil
		}
	}

	// Post normal message.
	b.Log.Debugf("=> Sending message %#v", msg)

	_, err = b.xc.Send(xmpp.Chat{
		Type:   groupchatType,
		Remote: msg.Channel + "@" + b.GetString("Muc"),
		Text:   msg.Username + msg.Text,
	})
	if err != nil {
		return "", err
	}

	// Generate a dummy ID because to avoid collision with other internal messages
	// However this does not provide proper Edits/Replies integration on XMPP side.
	msgID := xid.New().String()

	return msgID, nil
}

func (b *Bxmpp) createXMPP() error {
	// TODO: remove in release after first community fork release (N+2)
	if b.GetBool("NoTLS") {
		b.Log.Fatalf("NoTLS setting has been deprecated. If you'd like to disable StartTLS and start a plaintext connection, use NoStartTLS instead.")
	}

	var serverName string

	switch {
	case !b.GetBool("Anonymous"):
		if !strings.Contains(b.GetString("Jid"), "@") {
			return fmt.Errorf("%w: %s", errJidNoAt, b.GetString("Jid"))
		}

		serverName = strings.Split(b.GetString("Jid"), "@")[1]
	case !strings.Contains(b.GetString("Server"), ":"):
		serverName = strings.Split(b.GetString("Server"), ":")[0]
	default:
		serverName = b.GetString("Server")
	}

	tc := &tls.Config{
		ServerName:         serverName,
		InsecureSkipVerify: b.GetBool("SkipTLSVerify"), //nolint: gosec
	}

	options := xmpp.Options{
		Host:                         b.GetString("Server"),
		User:                         b.GetString("Jid"),
		Password:                     b.GetString("Password"),
		NoTLS:                        !b.GetBool("UseDirectTLS"),
		StartTLS:                     !b.GetBool("NoStartTLS"),
		TLSConfig:                    tc,
		Debug:                        b.GetBool("debug"),
		Session:                      true,
		Status:                       "",
		StatusMessage:                "",
		Resource:                     "",
		InsecureAllowUnencryptedAuth: !b.GetBool("UseDirectTLS") && b.GetBool("NoStartTLS"),
		DebugWriter:                  b.Log.Writer(),
		Mechanism:                    b.GetString("Mechanism"),
		NoPLAIN:                      b.GetBool("NoPLAIN"),
	}

	var err error

	b.xc, err = options.NewClient()

	return err
}

func (b *Bxmpp) manageConnection() {
	b.setConnected(true)

	initial := true
	bf := &backoff.Backoff{
		Min:    time.Second,
		Max:    5 * time.Minute,
		Jitter: true,
	}

	// Main connection loop. Each iteration corresponds to a successful
	// connection attempt and the subsequent handling of the connection.
	for {
		if initial {
			initial = false
		} else {
			b.Remote <- config.Message{
				Username: "system",
				Text:     "rejoin",
				Channel:  "",
				Account:  b.Account,
				Event:    config.EventRejoinChannels,
			}
		}

		err := b.handleXMPP()
		if err != nil {
			b.Log.WithError(err).Error("Disconnected.")
			b.setConnected(false)
		}

		// Reconnection loop using an exponential back-off strategy. We
		// only break out of the loop if we have successfully reconnected.
		for {
			d := bf.Duration()
			b.Log.Infof("Reconnecting in %s.", d)
			time.Sleep(d)

			b.Log.Infof("Reconnecting now.")

			err := b.createXMPP()
			if err == nil {
				b.setConnected(true)
				bf.Reset()

				break
			}

			b.Log.Warn("Failed to reconnect.")
		}
	}
}

func (b *Bxmpp) xmppKeepAlive() chan bool {
	done := make(chan bool)

	go func() {
		ticker := time.NewTicker(90 * time.Second)
		defer ticker.Stop()

		for {
			select {
			case <-ticker.C:
				b.Log.Debugf("PING")

				err := b.xc.PingC2S("", "")
				if err != nil {
					b.Log.Debugf("PING failed %#v", err)
				}
			case <-done:
				return
			}
		}
	}()

	return done
}

func (b *Bxmpp) handleXMPP() error {
	b.startTime = time.Now()

	done := b.xmppKeepAlive()
	defer close(done)

	for {
		m, err := b.xc.Recv()
		if err != nil {
			// An error together with AvatarData is non-fatal
			switch m.(type) {
			case xmpp.AvatarData:
				continue
			default:
				return err
			}
		}

		switch v := m.(type) {
		case xmpp.Chat:
			b.handleChat(v)
		case xmpp.AvatarData:
			b.handleDownloadAvatar(v)
			b.avatarAvailability[v.From] = true
			b.Log.Debugf("Avatar for %s is now available", v.From)
		case xmpp.Presence:
			// Do nothing.
		case xmpp.DiscoItems:
			b.discoverItems(v)
		case xmpp.DiscoResult:
			b.handleDiscoResult(v)
		case xmpp.Slot:
			b.handleUploadSlot(v)
		}
	}
}

// handleChat sends groupchat messages to the gateway and logs error messages from the server.
func (b *Bxmpp) handleChat(v xmpp.Chat) {
	if v.Type == "error" {
		b.Log.Warn("Received error message from the server")
		b.Log.Warnf("%#v", v)

		return
	}

	if v.Type != groupchatType {
		return
	}

	b.Log.Debugf("== Receiving %#v", v)

	// Skip invalid messages.
	if b.skipMessage(v) {
		return
	}

	var event string
	if strings.Contains(v.Text, "has set the subject to:") {
		event = config.EventTopicChange
	}

	rnick, rchan := b.parseJID(v.Remote)
	rmsg := config.Message{
		Username: rnick,
		Text:     v.Text,
		Channel:  rchan,
		Account:  b.Account,
		Avatar:   b.avatarURL(v.Remote),
		UserID:   v.Remote,
		// Here the stanza-id has been set by the server and can be used to provide replies
		// as explained in XEP-0461 https://xmpp.org/extensions/xep-0461.html#business-id
		ID:    v.StanzaID.ID,
		Event: event,
		Extra: make(map[string][]any),
	}

	// Check if we have an action event.
	var ok bool

	rmsg.Text, ok = b.replaceAction(rmsg.Text)
	if ok {
		rmsg.Event = config.EventUserAction
	}

	if b.handleDownloadFile(&rmsg, &v) {
		return
	}

	b.Log.Debugf("<= Sending message from %s on %s to gateway", rmsg.Username, b.Account)
	b.Log.Debugf("<= Message is %#v", rmsg)

	b.Remote <- rmsg
}

// avatarURL returns the avatar URL of remote once its avatar is available. The first time
// remote is seen, it requests the avatar data and returns "".
func (b *Bxmpp) avatarURL(remote string) string {
	available, sok := b.avatarAvailability[remote]
	if sok {
		if available {
			return getAvatar(b.avatarMap, remote, b.General)
		}

		return ""
	}

	b.Log.Debugf("Requesting avatar data")
	b.avatarAvailability[remote] = false

	err := b.xc.AvatarRequestData(remote)
	if err != nil {
		b.Log.Errorf("Requesting avatar of %s failed: %s", remote, err)
	}

	return ""
}

// discoverItems sends a disco info query to every item in v.
//
// Received a list of items, most likely from trying to find the HTTP upload server
// Send a disco info query to all items to find out which is which
//
// HTTP_UPLOAD_DISCO step 2
func (b *Bxmpp) discoverItems(v xmpp.DiscoItems) {
	for _, item := range v.Items {
		_, err := b.xc.DiscoverInfo(item.Jid)
		if err != nil {
			b.Log.WithError(err).Warnf("Failed to disco info from %s", item.Jid)
		}
	}
}

// handleDiscoResult records v as the HTTP upload component if it is a file store.
//
// Received disco info about a specific item, most likely from trying
// to find the HTTP upload server.
func (b *Bxmpp) handleDiscoResult(v xmpp.DiscoResult) {
	for _, identity := range v.Identities {
		if identity.Type != "file" || identity.Category != "store" {
			// Filter out disco info about everything else.
			continue
		}

		// HTTP_UPLOAD_DISCO step 3
		foundSize := b.extractMaxSizeFromX(&v.X)

		b.Log.Debugf("Found HTTP file upload component %s (maximum size: %d)", v.From, foundSize)
		b.Lock()
		b.httpUploadComponent = v.From
		b.httpUploadMaxSize = foundSize
		b.Unlock()
	}
}

// handleUploadSlot uploads the buffered file for slot v in the background, then announces it.
//
// HTTP_UPLOAD_SLOT step 2
func (b *Bxmpp) handleUploadSlot(v xmpp.Slot) {
	b.Log.Debugf("Received upload slot ID %s", v.ID)
	b.Lock()
	entry, ok := b.httpUploadBuffer[v.ID]
	b.Unlock()

	if !ok {
		b.Log.Warnf("Received upload slot ID %s doesn't match a known file", v.ID)
		return
	}

	b.Log.Debugf("Preparing to upload file %s to %s", entry.FileInfo.Name, v.Put.Url)

	go func() {
		headers := make(map[string]string)
		headers["Content-Type"] = entry.Mime

		for _, h := range v.Put.Headers {
			switch h.Name {
			case "Authorization", "Cookie", "Expires":
				b.Log.Debugf("Setting header %s to %s", h.Name, h.Value)
				headers[h.Name] = h.Value
			default:
				b.Log.Warnf("Unknown header from HTTP upload component: %s: %s", h.Name, h.Value)
			}
		}

		err := b.HttpUpload(http.MethodPut, v.Put.Url, headers, entry.FileInfo.Data, []int{http.StatusOK, http.StatusCreated})
		if err != nil {
			b.Log.WithError(err).Warnf("Failed to upload file %s", entry.FileInfo.Name)
		}

		// Actually perform the chat announcement
		// HTTP_UPLOAD_SLOT step 3
		b.announceUploadedFile(entry.To, entry.Text, entry.Description, v.Get.Url)
	}()
}

func (b *Bxmpp) replaceAction(text string) (string, bool) {
	if strings.HasPrefix(text, "/me ") {
		return strings.ReplaceAll(text, "/me ", ""), true
	}

	return text, false
}

// inspired by splitString() in mellium's jid.go
//
// only supports MUC JID formats (i.e. channel@server/nick) where the server is the only required part for a valid JID
// "@" and "/" are allowed in the nick.  would need reworking to support MIX format
func (b *Bxmpp) parseJID(remote string) (string, string) {
	rnick, rchan := "", ""

	s := strings.Index(remote, "/")
	if s != -1 { // nick field (resourcepart) exists
		if s != len(remote)-1 { // nick isn't empty
			rnick = remote[s+1:]
			remote = remote[:s]
		}
	}

	s = strings.Index(remote, "@")
	if s > 0 { // -1 means no localpart, 0 means invalid empty localpart, anything else is the channel name
		rchan = remote[:s]
	}

	return rnick, rchan
}

// skipMessage skips messages that need to be skipped
func (b *Bxmpp) skipMessage(message xmpp.Chat) bool {
	// skip messages from ourselves
	rnick, _ := b.parseJID(message.Remote)
	if rnick == b.GetString("Nick") {
		return true
	}

	// skip empty messages
	if message.Text == "" {
		return true
	}

	// skip subject messages
	if strings.Contains(message.Text, "</subject>") {
		return true
	}

	// do not show subjects on connect #732
	if strings.Contains(message.Text, "has set the subject to:") && time.Since(b.startTime) < time.Second*5 {
		return true
	}

	// skip delayed messages
	return !message.Stamp.IsZero() && time.Since(message.Stamp).Minutes() > 5
}

func (b *Bxmpp) setConnected(state bool) {
	b.Lock()
	b.connected = state
	b.Unlock()

	// We are now (re)connected, send a disco query to find out HTTP upload server
	// Ignore any errors encountered
	//
	// HTTP_UPLOAD_DISCO step 1
	_, err := b.xc.DiscoverServerItems()
	if err != nil {
		b.Log.WithError(err).Warn("Failed to discover server items")
	}
}
