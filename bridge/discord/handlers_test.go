package bdiscord

import (
	"io"
	"strings"
	"testing"

	"github.com/Better-Bridge/betterbridge/bridge/helper"
	"github.com/bwmarrin/discordgo"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
)

const (
	testEmbedTitle       = "blah"
	testEmbedDescription = "blah2"
	testEmbedURL         = "blah3"
	testEmbedAuthor      = "joe"
	testEmbedAuthorURL   = "https://example.org/joe"
)

func embedText(t *testing.T, format string, embed *discordgo.MessageEmbed) string {
	t.Helper()

	b, _, _ := newSendTestBridge(t, "EmbedFormat="+format+"\n")

	return b.handleEmbed(embed)
}

func TestHandleEmbedDefaultFormat(t *testing.T) {
	embed := &discordgo.MessageEmbed{Title: testEmbedTitle, Description: testEmbedDescription, URL: testEmbedURL}
	assert.Equal(t, " embed: blah - blah2 - blah3\n", embedText(t, `""`, embed))

	assert.Equal(t, " embed: blah -  - \n", embedText(t, `""`, &discordgo.MessageEmbed{Title: testEmbedTitle}),
		"a line with one value keeps its empty placeholders as nothing")
	assert.Empty(t, embedText(t, `""`, &discordgo.MessageEmbed{}), "an embed with no values writes nothing")
}

// However the author is written, its line is left out when the embed has no author and
// kept when it has one; lines with other values stay either way.
func TestHandleEmbedLeavesOutLinesWithoutValues(t *testing.T) {
	withAuthor := &discordgo.MessageEmbed{
		Title:  testEmbedTitle,
		URL:    testEmbedURL,
		Author: &discordgo.MessageEmbedAuthor{Name: testEmbedAuthor, URL: testEmbedAuthorURL},
	}
	withoutAuthor := &discordgo.MessageEmbed{Title: testEmbedTitle, URL: testEmbedURL}

	for _, authorLine := range []string{
		"[{AUTHOR}]({AUTHORURL})",
		"by {AUTHOR} <{AUTHORURL}>",
		"<a href=\\\"{AUTHORURL}\\\">{AUTHOR}</a>",
		"{AUTHOR}",
		"Author: {AUTHORURL}",
	} {
		format := `"\n` + authorLine + `\n{TITLE}\n{URL}\n{DESCRIPTION}"`

		text := embedText(t, format, withAuthor)
		assert.Contains(t, text, testEmbedTitle+"\n"+testEmbedURL+"\n", authorLine)
		assert.Contains(t, text, testEmbedAuthor, "author kept for %s", authorLine)

		assert.Equal(t, "\n"+testEmbedTitle+"\n"+testEmbedURL+"\n", embedText(t, format, withoutAuthor),
			"author line and empty description line left out for %s", authorLine)
	}

	assert.Equal(t, "blah by \n", embedText(t, `"{TITLE} by {AUTHOR}"`, withoutAuthor),
		"a line with a value is kept")
}

// An optional group is left out when its placeholders all have no value, and kept with
// whatever values it has otherwise.
func TestHandleEmbedOptionalGroups(t *testing.T) {
	nameOnly := &discordgo.MessageEmbed{Title: testEmbedTitle, Author: &discordgo.MessageEmbedAuthor{Name: testEmbedAuthor}}
	nameAndURL := &discordgo.MessageEmbed{
		Title:  testEmbedTitle,
		Author: &discordgo.MessageEmbedAuthor{Name: testEmbedAuthor, URL: testEmbedAuthorURL},
	}
	noAuthor := &discordgo.MessageEmbed{Title: testEmbedTitle}

	format := `"{AUTHOR}{? ({AUTHORURL})}\n{TITLE}"`
	assert.Equal(t, "joe (https://example.org/joe)\nblah\n", embedText(t, format, nameAndURL))
	assert.Equal(t, "joe\nblah\n", embedText(t, format, nameOnly), "a group without a value is left out")
	assert.Equal(t, "blah\n", embedText(t, format, noAuthor))

	nested := `"{TITLE}{? by {AUTHOR}{? <{AUTHORURL}>}}"`
	assert.Equal(t, "blah by joe <https://example.org/joe>\n", embedText(t, nested, nameAndURL))
	assert.Equal(t, "blah by joe\n", embedText(t, nested, nameOnly))
	assert.Equal(t, "blah\n", embedText(t, nested, noAuthor), "an outer group goes with the groups inside it")

	assert.Equal(t, "\nblah\n", embedText(t, `"\n{?Author: [{AUTHOR}]({AUTHORURL})}\n{TITLE}"`, noAuthor),
		"a line a left-out group leaves blank is left out")
	assert.Equal(t, "- blah\n", embedText(t, `"{?- }{TITLE}"`, noAuthor), "a group without placeholders is kept")
	assert.Equal(t, "blah {?open\n", embedText(t, `"{TITLE} {?open"`, noAuthor), "an unclosed group is text")
}

// Whatever brackets a value holds and wherever the format puts it, read as Markdown it
// shows as written and leaves the format's own Markdown around it intact.
func TestHandleEmbedValuesKeepTheFormatsMarkdown(t *testing.T) {
	logger := logrus.New()
	logger.SetOutput(io.Discard)

	render := func(format string, embed *discordgo.MessageEmbed) string {
		return strings.TrimSpace(helper.ParseMarkdown(embedText(t, format, embed), logrus.NewEntry(logger)))
	}

	for _, title := range []string{
		"[example] title with balanced brackets",
		"example title with an unmatched ] bracket",
		"example title with an unmatched [ bracket",
		"[[example]] title with nested brackets and ]",
		`example title with a back\slash at the end\`,
	} {
		embed := &discordgo.MessageEmbed{Title: title, URL: testEmbedAuthorURL}

		assert.Equal(t, `<a href="`+testEmbedAuthorURL+`">`+title+"</a>", render(`"[{TITLE}]({URL})"`, embed), title)
		assert.Equal(t, title, render(`"{TITLE}"`, embed), title)
		assert.Equal(t, "Title: "+title+" (link)", render(`"Title: {TITLE} (link)"`, embed), title)
	}
}

func TestHandleEmbedDoesNotExpandValues(t *testing.T) {
	embed := &discordgo.MessageEmbed{Title: "{URL}", Description: testEmbedDescription, URL: testEmbedURL}
	assert.Equal(t, "{URL} blah2\n", embedText(t, `"{TITLE} {DESCRIPTION}"`, embed))
}
