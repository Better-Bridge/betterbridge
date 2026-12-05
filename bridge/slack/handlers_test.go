package bslack

import (
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge/config"
	"github.com/slack-go/slack"
	"github.com/stretchr/testify/assert"
)

const attachedText = "attached"

func TestHandleAttachmentsText(t *testing.T) {
	tests := []struct {
		name       string
		text       string
		attachment slack.Attachment
		want       string
	}{
		{
			name:       "the message's own text is kept",
			text:       "own",
			attachment: slack.Attachment{Text: attachedText},
			want:       "own",
		},
		{
			name:       "an attachment's text",
			attachment: slack.Attachment{Text: attachedText},
			want:       attachedText,
		},
		{
			name:       "with a linked title and a footer",
			attachment: slack.Attachment{Title: "T", TitleLink: "https://t", Text: attachedText, Footer: "F"},
			want:       "[T](https://t)\nattached\n\nF",
		},
		{
			name:       "the fallback of an attachment without text",
			attachment: slack.Attachment{Fallback: "fallback"},
			want:       "fallback",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newConfiguredBridge("")
			msg := &slack.Msg{Attachments: []slack.Attachment{tt.attachment}}
			rmsg := &config.Message{Text: tt.text, Extra: make(map[string][]any)}

			b.handleAttachments(msg, rmsg)

			assert.Equal(t, tt.want, rmsg.Text)
			assert.Len(t, rmsg.Extra[sSlackAttachment], 1, "the attachments are kept for other bridges")
		})
	}
}

func TestHandleAttachmentsTextOfSeveral(t *testing.T) {
	b := newConfiguredBridge("")
	msg := &slack.Msg{Attachments: []slack.Attachment{
		{Title: "First", Text: "one"},
		{Text: "two", Footer: "F"},
		{Fallback: "three"},
		{},
	}}
	rmsg := &config.Message{Extra: make(map[string][]any)}

	b.handleAttachments(msg, rmsg)

	assert.Equal(t, "Firstone\ntwo\n\nF\nthree", rmsg.Text, "every attachment's text is kept, one per line")
}
