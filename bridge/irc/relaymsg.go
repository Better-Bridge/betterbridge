package birc

import (
	"strconv"
	"sync/atomic"

	"github.com/Better-Bridge/betterbridge/bridge/config"
	lru "github.com/hashicorp/golang-lru/v2"
	"github.com/lrstanley/girc"
)

const (
	labeledResponseCap = "labeled-response"
	messageTagsCap     = "message-tags"
	tagLabel           = "label"
	// relayLabelPrefix starts the label of every RELAYMSG line.
	relayLabelPrefix = "rm"
	// A refused RELAYMSG line sent again as a PRIVMSG gets these around its nick.
	relayFallbackOpen  = "<"
	relayFallbackClose = "> "
)

// supportedCaps returns the capabilities the bridge asks for besides girc's own, when
// the server offers them.
func supportedCaps() map[string][]string {
	return map[string][]string{
		"overdrivenetworks.com/relaymsg": nil,
		"draft/relaymsg":                 nil,
		"echo-message":                   nil,
		labeledResponseCap:               nil,
	}
}

// relayedMsgs keeps the last RELAYMSG lines by their label, so that a line the server
// refuses can be sent again as a PRIVMSG.
type relayedMsgs struct {
	next  atomic.Uint64
	lines *lru.Cache[string, config.Message]
}

func newRelayedMsgs() *relayedMsgs {
	lines, _ := lru.New[string, config.Message](maxPendingEcho)

	return &relayedMsgs{lines: lines}
}

// add keeps msg and returns the label to send it with.
func (r *relayedMsgs) add(msg config.Message) string {
	label := relayLabelPrefix + strconv.FormatUint(r.next.Add(1), 10)
	r.lines.Add(label, msg)

	return label
}

// take returns and forgets the message sent with label.
func (r *relayedMsgs) take(label string) (config.Message, bool) {
	msg, ok := r.lines.Get(label)
	if ok {
		r.lines.Remove(label)
	}

	return msg, ok
}

// isRelayEcho reports whether event is a line the bridge sent with RELAYMSG, which the
// server tags with the bridge's nick. "relaymsg" is the tag's name before the draft.
func (b *Birc) isRelayEcho(event girc.Event) bool {
	for _, tag := range []string{"draft/relaymsg", "relaymsg"} {
		if relayedNick, ok := event.Tags.Get(tag); ok && relayedNick == b.Nick {
			return true
		}
	}

	return false
}

// handleRelayMsgRefused sends a RELAYMSG line the server refused again as a PRIVMSG,
// with the relayed nick at the start of the text, so that the message is not lost.
func (b *Birc) handleRelayMsgRefused(_ *girc.Client, event girc.Event) {
	if len(event.Params) < 1 || event.Params[0] != cmdRelayMsg {
		return
	}

	label, ok := event.Tags.Get(tagLabel)
	if !ok {
		return
	}

	msg, ok := b.relayed.take(label)
	if !ok {
		return
	}

	b.Log.Infof("Sending a refused RELAYMSG line to %s as a PRIVMSG", msg.Channel)

	msg.Username = relayFallbackOpen + msg.Username + relayFallbackClose
	b.sendPrivmsg(msg)
}
