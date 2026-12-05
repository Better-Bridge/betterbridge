package bdiscord

import (
	"strings"
	"time"

	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/bwmarrin/discordgo"
	"github.com/davecgh/go-spew/spew"
)

func (b *Bdiscord) messageDelete(s *discordgo.Session, m *discordgo.MessageDelete) {
	if m.GuildID != b.guildID {
		b.Log.Debugf("Ignoring messageDelete because it originates from a different guild")
		return
	}

	rmsg := config.Message{Account: b.Account, ID: m.ID, Event: config.EventMsgDelete, Text: config.EventMsgDelete}
	rmsg.Channel = b.getChannelName(m.ChannelID)

	b.Log.Debugf("<= Sending message from %s to gateway", b.Account)
	b.Log.Debugf("<= Message is %#v", rmsg)

	b.Remote <- rmsg
}

// TODO(qaisjp): if other bridges support bulk deletions, it could be fanned out centrally
func (b *Bdiscord) messageDeleteBulk(s *discordgo.Session, m *discordgo.MessageDeleteBulk) {
	if m.GuildID != b.guildID {
		b.Log.Debugf("Ignoring messageDeleteBulk because it originates from a different guild")
		return
	}

	for _, msgID := range m.Messages {
		rmsg := config.Message{
			Account: b.Account,
			ID:      msgID,
			Event:   config.EventMsgDelete,
			Text:    config.EventMsgDelete,
			Channel: b.getChannelName(m.ChannelID),
		}

		b.Log.Debugf("<= Sending message from %s to gateway", b.Account)
		b.Log.Debugf("<= Message is %#v", rmsg)

		b.Remote <- rmsg
	}
}

func (b *Bdiscord) messageReactionAdd(s *discordgo.Session, m *discordgo.MessageReactionAdd) {
	b.handleReaction(m.MessageReaction, config.EventReactionAdd)
}

func (b *Bdiscord) messageReactionRemove(s *discordgo.Session, m *discordgo.MessageReactionRemove) {
	b.handleReaction(m.MessageReaction, config.EventReactionRemove)
}

func (b *Bdiscord) handleReaction(r *discordgo.MessageReaction, event string) {
	if r.GuildID != b.guildID {
		b.Log.Debugf("Ignoring reaction because it originates from a different guild")
		return
	}

	// The bot's own reactions are the ones bridged from elsewhere.
	if r.UserID == b.userID {
		return
	}

	// Custom guild emoji can't be shown on other platforms.
	if r.Emoji.ID != "" {
		return
	}

	var rmsg config.Message

	rmsg.Account, rmsg.Event, rmsg.ID, rmsg.UserID = b.Account, event, r.MessageID, r.UserID
	rmsg.Text, rmsg.Channel = r.Emoji.Name, b.getChannelName(r.ChannelID)

	b.Log.Debugf("<= Sending reaction from %s to gateway", b.Account)
	b.Log.Debugf("<= Message is %#v", rmsg)

	b.Remote <- rmsg
}

func (b *Bdiscord) messageEvent(s *discordgo.Session, m *discordgo.Event) {
	b.Log.Debug(spew.Sdump(m.Struct))
}

func (b *Bdiscord) messageTyping(s *discordgo.Session, m *discordgo.TypingStart) {
	if m.GuildID != b.guildID {
		b.Log.Debugf("Ignoring messageTyping because it originates from a different guild")
		return
	}

	if !b.GetBool("ShowUserTyping") {
		return
	}

	// Ignore our own typing messages
	if m.UserID == b.userID {
		return
	}

	rmsg := config.Message{Account: b.Account, Event: config.EventUserTyping}

	rmsg.Channel = b.getChannelName(m.ChannelID)
	b.Remote <- rmsg
}

func (b *Bdiscord) messageUpdate(s *discordgo.Session, m *discordgo.MessageUpdate) {
	if m.GuildID != b.guildID {
		b.Log.Debugf("Ignoring messageUpdate because it originates from a different guild")
		return
	}

	if b.GetBool("EditDisable") {
		return
	}
	// only when message is actually edited
	if m.EditedTimestamp != nil {
		// message must have been edited within EditMaxDays
		// (there is a discord glitch where old message edits get sent without user interaction)
		if b.GetInt("EditMaxDays") != 0 && time.Since(*m.EditedTimestamp) >= time.Duration(b.GetInt("EditMaxDays"))*24*time.Hour {
			return
		}

		b.Log.Debugf("Sending edit message")
		m.Content += b.GetString("EditSuffix")
		msg := &discordgo.MessageCreate{
			Message: m.Message,
		}
		b.messageCreate(s, msg)
	}
}

func (b *Bdiscord) handleQuote(s *discordgo.Session, m *discordgo.Message, msg string) string {
	if b.GetBool("QuoteDisable") {
		return msg
	}

	if m.MessageReference == nil {
		return msg
	}

	refMsgRef := m.MessageReference

	refMsg, err := s.ChannelMessage(refMsgRef.ChannelID, refMsgRef.MessageID)
	if err != nil {
		b.Log.Errorf("Error getting quoted message %s:%s: %s", refMsgRef.ChannelID, refMsgRef.MessageID, err)
		return msg
	}

	quoteMessage := refMsg.Content
	quoteNick := refMsg.Author.Username

	fromWebhook := m.WebhookID != ""
	if !fromWebhook && b.GetBool("UseDiscriminator") {
		quoteNick += "#" + refMsg.Author.Discriminator
	}

	format := b.GetString("quoteformat")
	if format == "" {
		format = "{MESSAGE} (re @{QUOTENICK}: {QUOTEMESSAGE})"
	}

	quoteMessagelength := len([]rune(quoteMessage))
	if b.GetInt("QuoteLengthLimit") != 0 && quoteMessagelength >= b.GetInt("QuoteLengthLimit") {
		runes := []rune(quoteMessage)

		quoteMessage = string(runes[0:b.GetInt("QuoteLengthLimit")])
		if quoteMessagelength > b.GetInt("QuoteLengthLimit") {
			quoteMessage += "..."
		}
	}

	format = strings.ReplaceAll(format, "{MESSAGE}", m.Content)
	format = strings.ReplaceAll(format, "{QUOTENICK}", quoteNick)
	format = strings.ReplaceAll(format, "{QUOTEMESSAGE}", quoteMessage)

	return format
}

// senderName returns the name to relay for the author of m: the server nick, or with
// UseUserName the username (plus the discriminator with UseDiscriminator). Webhook
// messages always use the name they were sent with.
func (b *Bdiscord) senderName(m *discordgo.MessageCreate) string {
	fromWebhook := m.WebhookID != ""
	if !fromWebhook && !b.GetBool("UseUserName") {
		return b.getNick(m.Author, m.GuildID)
	}

	if !fromWebhook && b.GetBool("UseDiscriminator") {
		return m.Author.Username + "#" + m.Author.Discriminator
	}

	return m.Author.Username
}

func (b *Bdiscord) messageCreate(s *discordgo.Session, m *discordgo.MessageCreate) {
	if m.GuildID != b.guildID {
		b.Log.Debugf("Ignoring messageCreate because it originates from a different guild")
		return
	}

	// not relay our own messages
	if m.Author.Username == b.nick {
		return
	}
	// if using webhooks, do not relay if it's ours
	if m.Author.Bot && b.transmitter.HasWebhook(m.Author.ID) {
		return
	}

	rmsg := config.Message{Account: b.Account, Avatar: "https://cdn.discordapp.com/avatars/" + m.Author.ID + "/" + m.Author.Avatar + ".jpg", UserID: "@" + m.Author.Username, ID: m.ID, Extra: make(map[string][]any)} // here we use .jpg over .webp for wider support across bridges and clients in general. discord automatically converts as needed anyhow.

	b.Log.Debugf("== Receiving event %#v", m.Message)

	rmsg.Text = b.messageText(m)

	// set channel name
	rmsg.Channel = b.getChannelName(m.ChannelID)

	rmsg.Username = b.senderName(m)

	// do we have a /me action
	var ok bool

	rmsg.Text, ok = b.replaceAction(rmsg.Text)
	if ok {
		rmsg.Event = config.EventUserAction
	}

	// Replace emotes
	rmsg.Text = replaceEmotes(rmsg.Text)

	// Handle Reply thread
	rmsg.Text = b.handleQuote(s, m.Message, rmsg.Text)

	// Add our parent id if it exists, and if it's not referring to a message in another channel
	if ref := m.MessageReference; ref != nil && ref.ChannelID == m.ChannelID {
		rmsg.ParentID = ref.MessageID
	}

	// no empty messages
	if rmsg.Text == "" && len(m.Attachments) == 0 {
		return
	}

	// if no attachments, send the message as-is
	if len(m.Attachments) == 0 {
		b.Log.Debugf("<= Sending message from %s on %s to gateway", m.Author.Username, b.Account)
		b.Log.Debugf("<= Message is %#v", rmsg)

		b.Remote <- rmsg

		return
	}

	// We process attachments last, after all pre-processing is done
	// Perform the operations in the background, so we can process other
	// messages while we download the attachments.
	go b.sendWithAttachments(rmsg, m)
}

// messageText returns the text of m with channel and user mentions replaced, plus its
// embeds when ShowEmbeds is set.
func (b *Bdiscord) messageText(m *discordgo.MessageCreate) string {
	var text strings.Builder

	if m.Content != "" {
		m.Content = b.replaceChannelMentions(m.Content)

		content, err := m.ContentWithMoreMentionsReplaced(b.c)
		if err != nil {
			b.Log.Errorf("ContentWithMoreMentionsReplaced failed: %s", err)

			content = m.ContentWithMentionsReplaced()
		}

		text.WriteString(content)
	}

	// if we have embedded content add it to text
	if b.GetBool("ShowEmbeds") && m.Embeds != nil {
		for _, embed := range m.Embeds {
			text.WriteString(b.handleEmbed(embed))
		}
	}

	return text.String()
}

// sendWithAttachments downloads the attachments of m into rmsg and sends it to the gateway,
// unless it has no text and every download failed.
func (b *Bdiscord) sendWithAttachments(rmsg config.Message, m *discordgo.MessageCreate) {
	count := 0

	for _, attach := range m.Attachments {
		err := b.AddAttachmentFromURL(&rmsg, attach.Filename, attach.ID, "", attach.URL)
		if err != nil {
			b.Log.WithError(err).Warnf("Failed to download attachment %s", attach.Filename)
			continue
		}

		count += 1
	}

	if rmsg.Text == "" && count == 0 {
		b.Log.Warnf("Skipping message because there is no text and file uploads all failed")
		return
	}

	b.Log.Debugf("<= Sending message attachments from %s on %s to gateway", m.Author.Username, b.Account)
	b.Log.Debugf("<= Message is %#v", rmsg)

	b.Remote <- rmsg
}

func (b *Bdiscord) memberUpdate(s *discordgo.Session, m *discordgo.GuildMemberUpdate) {
	if m.GuildID != b.guildID {
		b.Log.Debugf("Ignoring memberUpdate because it originates from a different guild")
		return
	}

	if m.Member == nil {
		b.Log.Warnf("Received member update with no member information: %#v", m)
	}

	b.membersMutex.Lock()
	defer b.membersMutex.Unlock()

	if currMember, ok := b.userMemberMap[m.User.ID]; ok {
		b.Log.Debugf(
			"%s: memberupdate: user %s (nick %s) changes nick to %s",
			b.Account,
			m.User.Username,
			b.userMemberMap[m.Member.User.ID].Nick,
			m.Nick,
		)
		delete(b.nickMemberMap, currMember.User.Username)
		delete(b.nickMemberMap, currMember.Nick)
		delete(b.userMemberMap, m.User.ID)
	}

	b.userMemberMap[m.User.ID] = m.Member

	b.nickMemberMap[m.User.Username] = m.Member
	if m.Nick != "" {
		b.nickMemberMap[m.Nick] = m.Member
	}
}

func (b *Bdiscord) memberAdd(s *discordgo.Session, m *discordgo.GuildMemberAdd) {
	if m.GuildID != b.guildID {
		b.Log.Debugf("Ignoring memberAdd because it originates from a different guild")
		return
	}

	if b.GetBool("nosendjoinpart") {
		return
	}

	if m.Member == nil {
		b.Log.Warnf("Received member update with no member information: %#v", m)
		return
	}

	username := m.User.Username
	if m.Nick != "" {
		username = m.Nick
	}

	rmsg := config.Message{
		Account:  b.Account,
		Event:    config.EventJoin,
		Username: "system",
		Text:     username + " joins",
	}
	b.Log.Debugf("<= Sending message from %s to gateway", b.Account)
	b.Log.Debugf("<= Message is %#v", rmsg)

	b.Remote <- rmsg
}

func (b *Bdiscord) memberRemove(s *discordgo.Session, m *discordgo.GuildMemberRemove) {
	if m.GuildID != b.guildID {
		b.Log.Debugf("Ignoring memberRemove because it originates from a different guild")
		return
	}

	if b.GetBool("nosendjoinpart") {
		return
	}

	if m.Member == nil {
		b.Log.Warnf("Received member update with no member information: %#v", m)
		return
	}

	username := m.User.Username
	if m.Nick != "" {
		username = m.Nick
	}

	rmsg := config.Message{
		Account:  b.Account,
		Event:    config.EventLeave,
		Username: "system",
		Text:     username + " leaves",
	}
	b.Log.Debugf("<= Sending message from %s to gateway", b.Account)
	b.Log.Debugf("<= Message is %#v", rmsg)

	b.Remote <- rmsg
}

// handleEmbed writes an embed in the EmbedFormat. An optional group {?...} is left out
// when its placeholders all have no value, and so is a format line whose placeholders all
// have no value or that a left-out group leaves blank.
func (b *Bdiscord) handleEmbed(embed *discordgo.MessageEmbed) string {
	format := b.GetString("EmbedFormat")
	if format == "" {
		format = " embed: {TITLE} - {DESCRIPTION} - {URL}"
	}

	values := embedValues(embed)
	replacer := valueReplacer(values)

	var lines []string

	for line := range strings.SplitSeq(format, "\n") {
		expanded := expandGroups(line, values)
		if hasOnlyEmptyPlaceholders(expanded, values) || (expanded != line && strings.TrimSpace(expanded) == "") {
			continue
		}

		lines = append(lines, replacer.Replace(expanded))
	}

	result := strings.Join(lines, "\n")
	if result != "" {
		result += "\n"
	}

	return result
}

// embedValue is an EmbedFormat placeholder and its value in an embed.
type embedValue struct {
	placeholder, value string
}

// embedValues returns every EmbedFormat placeholder with its value in embed, empty for
// the parts the embed doesn't have.
func embedValues(embed *discordgo.MessageEmbed) []embedValue {
	var footer, image, thumbnail, video, provider, author, authorURL string

	if embed.Footer != nil {
		footer = embed.Footer.Text
	}

	if embed.Image != nil {
		image = embed.Image.URL
	}

	if embed.Thumbnail != nil {
		thumbnail = embed.Thumbnail.URL
	}

	if embed.Video != nil {
		video = embed.Video.URL
	}

	if embed.Provider != nil {
		provider = embed.Provider.URL
	}

	if embed.Author != nil {
		author, authorURL = embed.Author.Name, embed.Author.URL
	}

	return []embedValue{
		{"{URL}", embed.URL},
		{"{TITLE}", embed.Title},
		{"{DESCRIPTION}", embed.Description},
		{"{TIME}", embed.Timestamp},
		{"{FOOTER}", footer},
		{"{IMAGE}", image},
		{"{THUMBNAIL}", thumbnail},
		{"{VIDEO}", video},
		{"{PROVIDER}", provider},
		{"{AUTHOR}", author},
		{"{AUTHORURL}", authorURL},
	}
}

// bracketEscaper escapes the characters with which a value could end or start Markdown
// link syntax that the EmbedFormat writes around it.
var bracketEscaper = strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`)

// valueReplacer replaces every placeholder with its value, brackets escaped wherever the
// format puts it. The values are written as they are, never read as placeholders.
func valueReplacer(values []embedValue) *strings.Replacer {
	pairs := make([]string, 0, 2*len(values))
	for _, v := range values {
		pairs = append(pairs, v.placeholder, bracketEscaper.Replace(v.value))
	}

	return strings.NewReplacer(pairs...)
}

// hasOnlyEmptyPlaceholders reports whether line holds placeholders and none of them has
// a value.
func hasOnlyEmptyPlaceholders(line string, values []embedValue) bool {
	found := false

	for _, v := range values {
		if !strings.Contains(line, v.placeholder) {
			continue
		}

		if v.value != "" {
			return false
		}

		found = true
	}

	return found
}

// expandGroups removes the optional groups {?...} in line whose placeholders all have no
// value and keeps the text of the others. Groups nest; one left open is kept as text.
func expandGroups(line string, values []embedValue) string {
	const groupOpen = "{?"

	var out strings.Builder

	for {
		start := strings.Index(line, groupOpen)
		if start < 0 {
			break
		}

		end := groupEnd(line, start)
		if end < 0 {
			break
		}

		out.WriteString(line[:start])

		inner := line[start+len(groupOpen) : end]
		if !hasOnlyEmptyPlaceholders(inner, values) {
			out.WriteString(expandGroups(inner, values))
		}

		line = line[end+1:]
	}

	out.WriteString(line)

	return out.String()
}

// groupEnd returns the index of the brace closing the group that opens at start, counting
// the braces of placeholders and nested groups inside it, or -1 when it isn't closed.
func groupEnd(line string, start int) int {
	depth := 0

	for i := start; i < len(line); i++ {
		switch line[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}

	return -1
}
