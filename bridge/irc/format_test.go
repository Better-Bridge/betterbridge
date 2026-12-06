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

	plainText = "plain"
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
		{"toggled off before any text", ircBold + ircBold + plainText, plainText},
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

// Markdown from the other bridges reaches IRC with its styles as IRC codes, read as
// CommonMark like the Matrix bridge reads it.
func TestMarkdownToIRC(t *testing.T) {
	tests := []struct {
		name string
		md   string
		irc  string
	}{
		{"bold", "a **bold** b", "a " + ircBold + "bold" + ircBold + " b"},
		{"bold with underscores", "__bold__", ircBold + "bold" + ircBold},
		{"italic", "*it* and _it_", ircItalic + "it" + ircItalic + " and " + ircItalic + "it" + ircItalic},
		{"strikethrough", "~~gone~~ ~one~", ircStrike + "gone" + ircStrike + " " + ircStrike + "one" + ircStrike},
		{"code", "run `go test`", "run " + ircMono + "go test" + ircMono},
		{"code with a backtick", "``a`b``", ircMono + "a`b" + ircMono},
		{"marks inside code stay text", "`**not bold**`", ircMono + "**not bold**" + ircMono},
		{"nested", "**b *i* b**", ircBold + "b " + ircItalic + "i" + ircItalic + " b" + ircBold},
		{"bold and italic", "***both***", ircItalic + ircBold + "both" + ircBold + ircItalic},
		{"bold across a line break", "**a\nb**", ircBold + "a" + ircBold + "\n" + ircBold + "b" + ircBold},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.irc, markdownToIRC(tt.md))
		})
	}
}

// Text that CommonMark doesn't format reaches IRC exactly as it was written.
func TestMarkdownToIRCKeepsOtherTextAsWritten(t *testing.T) {
	for _, text := range []string{
		"",
		"plain text",
		"snake_case_name and 2 * 3 * 4",
		"**unclosed and *also",
		"- item\n1. item\n* item",
		"    indented code",
		"[not a link] and [also not](",
		"a < b > c and 1 # 2",
		`a \q b and a hard\` + "\nbreak",
		"ünïcödé 🎉",
	} {
		assert.Equal(t, text, markdownToIRC(text))
	}
}

// Markdown IRC can't show loses its syntax and keeps its text; links and images keep
// their URL, as IRC clients make it clickable.
func TestMarkdownToIRCStripsWhatIRCCantShow(t *testing.T) {
	const url = "https://example.com/commit-link"

	tests := []struct {
		name, md, irc string
	}{
		{"link", "see [example title](" + url + ") now", "see example title " + url + " now"},
		{"link with a title", "[example title](" + url + ` "a title")`, "example title " + url},
		{"link whose text is its URL", "[" + url + "](" + url + ")", url},
		{"link without a URL", "[example title]()", "example title"},
		{"link with styled text", "[**example** title](" + url + ")", ircBold + "example" + ircBold + " title " + url},
		{"bold link", "**[example title](" + url + ")**", ircBold + "example title " + url + ircBold},
		{"reference link", "[example title][ref]\n\n[ref]: " + url, "example title " + url + "\n\n[ref]: " + url},
		{"image", "![example picture](https://example.com/picture.png)", "https://example.com/picture.png"},
		{"image in a link", "[![example picture](https://example.com/p.png)](" + url + ")",
			"https://example.com/p.png " + url},
		{"autolink", "<https://example.com>", "https://example.com"},
		{"autolink twice", "<https://example.com> and <https://example.com>", "https://example.com and https://example.com"},
		{"heading", "# example heading\ntext", "example heading\ntext"},
		{"heading with closing marks", "## example heading ##", "example heading"},
		{"setext heading", "example heading\n===\ntext", "example heading\ntext"},
		{"quote", "> example quote\n> second line", "example quote\nsecond line"},
		{"nested quote", "> outer\n>> inner", "outer\ninner"},
		{"quoted list keeps its marks", "> - item", "- item"},
		{"code block", "```go\nx := 1\ny := 2\n```", ircMono + "x := 1" + ircMono + "\n" + ircMono + "y := 2" + ircMono},
		{"quoted code block", "> ```\n> code\n> ```", ircMono + "code" + ircMono},
		{"unclosed code block", "```\ncode", ircMono + "code" + ircMono},
		{"inline HTML", "a <b>bold</b> word", "a bold word"},
		{"HTML block", "<div>\nexample text\n</div>", "\nexample text\n"},
		{"styles in block syntax", "# x\n> y\n- **z**", "x\ny\n- " + ircBold + "z" + ircBold},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.irc, markdownToIRC(tt.md), "markdown %q", tt.md)
		})
	}
}

// Backslash escapes outside code show the escaped character alone, as Matrix shows them.
func TestMarkdownToIRCShowsEscapedCharacters(t *testing.T) {
	tests := []struct {
		md, irc string
	}{
		{`\*not italic\*`, "*not italic*"},
		{`[unmatched \] and \[ brackets](https://example.org)`, "unmatched ] and [ brackets https://example.org"},
		{`[example author\[bot\]](https://example.org)`, "example author[bot] https://example.org"},
		{`back\\slash`, `back\slash`},
		{`**bold \*star\***`, ircBold + "bold *star*" + ircBold},
		{"`\\[code\\]` \\[text\\]", ircMono + `\[code\]` + ircMono + " [text]"},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.irc, markdownToIRC(tt.md), tt.md)
	}
}

// IRC styles survive the way through the other bridges and back.
func TestMarkdownToIRCRoundTrip(t *testing.T) {
	for _, irc := range []string{
		ircBold + "bold" + ircBold + " " + ircItalic + "italic" + ircItalic + " " + ircStrike + "s" + ircStrike,
		ircMono + "x := 1" + ircMono + " and " + ircBold + "b " + ircItalic + "bi" + ircItalic + ircBold,
		"un" + ircBold + "believ" + ircBold + "able",
		ircBold + "a " + ircItalic + "b" + ircBold + " c" + ircItalic,
	} {
		md := ircToMarkdown(irc)
		assert.Equal(t, md, ircToMarkdown(markdownToIRC(md)), "irc %q", irc)
	}
}

// Styles are closed at the end of every IRC line and opened again on the next.
func TestCarryFormatting(t *testing.T) {
	assert.Equal(t,
		[]string{ircBold + "a b" + ircBold, ircBold + "c" + ircBold + " d", "e"},
		carryFormatting([]string{ircBold + "a b", "c" + ircBold + " d", "e"}))
	assert.Equal(t,
		[]string{ircBold + ircItalic + "a" + ircItalic + ircBold, ircBold + ircItalic + "b" + ircReset},
		carryFormatting([]string{ircBold + ircItalic + "a", "b" + ircReset}))
	assert.Equal(t, []string{plainText, "lines"}, carryFormatting([]string{plainText, "lines"}))
}

func TestIRCToMarkdownKeepsTextWithoutCodes(t *testing.T) {
	for _, text := range []string{"", plainText, "*already* marked", "ünïcödé 🎉", "a  b\tc"} {
		assert.Equal(t, text, ircToMarkdown(text))
	}
}
