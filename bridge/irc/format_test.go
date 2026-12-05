package birc

import (
	"io"
	"strings"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge/helper"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

const (
	ircBold      = "\x02"
	ircItalic    = "\x1d"
	ircUnderline = "\x1f"
	ircStrike    = "\x1e"
	ircMono      = "\x11"
	ircColor     = "\x03"
	ircHexColor  = "\x04"
	ircReverse   = "\x16"
	ircReset     = "\x0f"
)

// rendered is what a Markdown-reading bridge (Matrix, through helper.ParseMarkdown) makes
// of the Markdown the IRC bridge writes for an IRC line.
func rendered(ircText string) string {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	return strings.TrimSpace(helper.ParseMarkdown(ircToMarkdown(ircText), logrus.NewEntry(logger)))
}

// IRC formatting reaches Markdown-reading bridges with the same styles.
func TestIRCToMarkdownRendersTheSameStyles(t *testing.T) {
	tests := []struct {
		name string
		irc  string
		html string
	}{
		{"plain text", "just text", "just text"},
		{"bold", ircBold + "bold" + ircBold + " text", "<strong>bold</strong> text"},
		{"italic", ircItalic + "italic" + ircItalic, "<em>italic</em>"},
		{"strikethrough", ircStrike + "gone" + ircStrike, "<del>gone</del>"},
		{"monospace", ircMono + "x := 1" + ircMono, "<code>x := 1</code>"},
		{"inside a word", "un" + ircBold + "believ" + ircBold + "able", "un<strong>believ</strong>able"},
		{"left open at the end", "a " + ircBold + "bold", "a <strong>bold</strong>"},
		{"nested", ircBold + "b " + ircItalic + "bi" + ircItalic + " b" + ircBold,
			"<strong>b <em>bi</em> b</strong>"},
		{"bold and italic at once", ircBold + ircItalic + "both" + ircReset + " plain",
			"<em><strong>both</strong></em> plain"},
		{"overlapping", ircBold + "a " + ircItalic + "b" + ircBold + " c" + ircItalic,
			"<strong>a <em>b</em></strong> <em>c</em>"},
		{"reset ends everything", ircBold + ircStrike + "x" + ircReset + " y", "<strong><del>x</del></strong> y"},
		{"spaces stay outside the marks", ircBold + " spaced " + ircBold + "next",
			"<strong>spaced</strong> next"},
		{"styles inside monospace stay out of the code", ircMono + "a" + ircBold + "b" + ircMono + "c" + ircBold,
			"<code>ab</code><strong>c</strong>"},
		{"bold around monospace", ircBold + "x " + ircMono + "y" + ircMono + " z" + ircBold,
			"<strong>x <code>y</code> z</strong>"},
		{"toggled off before any text", ircBold + ircBold + "plain", "plain"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.html, rendered(tt.irc), "markdown %q", ircToMarkdown(tt.irc))
		})
	}
}

// Formatting without a Markdown mark is dropped and its text kept.
func TestIRCToMarkdownDropsCodesWithoutAMark(t *testing.T) {
	tests := []struct {
		name string
		irc  string
		want string
	}{
		{"underline", ircUnderline + "under" + ircUnderline, "under"},
		{"reverse", ircReverse + "rev" + ircReverse, "rev"},
		{"foreground colour", ircColor + "4red" + ircColor + " text", "red text"},
		{"two-digit colour before a digit", ircColor + "041st", "1st"},
		{"colour with background", ircColor + "04,12both", "both"},
		{"comma that is not a background", ircColor + "04,word", ",word"},
		{"colour reset", "a" + ircColor + "b", "ab"},
		{"hex colour", ircHexColor + "FF0000red" + ircHexColor, "red"},
		{"hex colour with background", ircHexColor + "FF0000,00FF00both", "both"},
		{"reset alone", "a" + ircReset + "b", "ab"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, ircToMarkdown(tt.irc))
		})
	}
}

func TestIRCToMarkdownKeepsTextWithoutCodes(t *testing.T) {
	for _, text := range []string{"", "plain", "*already* marked", "ünïcödé 🎉", "a  b\tc"} {
		assert.Equal(t, text, ircToMarkdown(text))
	}
}
