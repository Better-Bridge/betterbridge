package birc

import (
	"cmp"
	"slices"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	gtext "github.com/yuin/goldmark/text"
)

// IRC formatting codes (modern.ircdocs.horse/formatting).
const (
	codeBold      = '\x02'
	codeColor     = '\x03'
	codeHexColor  = '\x04'
	codeMono      = '\x11'
	codeReverse   = '\x16'
	codeItalic    = '\x1d'
	codeStrike    = '\x1e'
	codeUnderline = '\x1f'
	codeReset     = '\x0f'
)

// mdStyle is a style with a Markdown mark, in the order marks are opened; monospace is
// last, as nothing can be marked inside a code span.
type mdStyle int

const (
	styleBold mdStyle = iota
	styleItalic
	styleStrike
	styleMono
	styleCount
)

var styleMarks = [styleCount]string{"**", "*", "~~", "`"}

// mdWriter writes IRC text as Markdown. Marks go next to text only, as CommonMark
// doesn't format "** x**": whitespace waits in pending until the marks around it are
// known.
type mdWriter struct {
	out     strings.Builder
	pending strings.Builder
	wanted  [styleCount]bool
	open    []mdStyle
}

// ircToMarkdown turns IRC formatting codes into Markdown marks, as the Telegram bridge
// does with its formatting. Codes without a mark (underline, colours, reverse) are
// dropped and their text kept.
func ircToMarkdown(text string) string {
	if !strings.ContainsFunc(text, isFormatCode) {
		return text
	}

	var w mdWriter

	for i := 0; i < len(text); i++ {
		c := text[i]

		switch c {
		case codeBold:
			w.toggle(styleBold)
		case codeItalic:
			w.toggle(styleItalic)
		case codeStrike:
			w.toggle(styleStrike)
		case codeMono:
			w.toggle(styleMono)
		case codeReset:
			w.wanted = [styleCount]bool{}
		case codeColor:
			i = skipColor(text, i, 2, isDigit)
		case codeHexColor:
			i = skipColor(text, i, 6, isHexDigit)
		case codeUnderline, codeReverse:
		case ' ', '\t', '\n', '\r':
			w.pending.WriteByte(c)
		default:
			w.sync()
			w.out.WriteByte(c)
		}
	}

	w.wanted = [styleCount]bool{}
	w.sync()
	w.out.WriteString(w.pending.String())

	return w.out.String()
}

func (w *mdWriter) toggle(style mdStyle) {
	w.wanted[style] = !w.wanted[style]
}

// sync closes and opens marks so the open ones match the wanted styles, before text.
func (w *mdWriter) sync() {
	// Inside a code span marks would show as text, so other styles wait until it ends.
	if len(w.open) > 0 && w.open[len(w.open)-1] == styleMono && w.wanted[styleMono] {
		w.flushPending()
		return
	}

	// Marks nest, so closing one closes those opened after it.
	keep := 0
	for keep < len(w.open) && w.wanted[w.open[keep]] {
		keep++
	}

	for _, style := range slices.Backward(w.open[keep:]) {
		w.out.WriteString(styleMarks[style])
	}

	w.open = w.open[:keep]
	w.flushPending()

	for style := range styleCount {
		if w.wanted[style] && !slices.Contains(w.open, style) {
			w.out.WriteString(styleMarks[style])
			w.open = append(w.open, style)
		}
	}
}

func (w *mdWriter) flushPending() {
	w.out.WriteString(w.pending.String())
	w.pending.Reset()
}

// skipColor returns the index of the last byte of a colour code at text[i]: up to size
// digits for the foreground, and a comma with up to size digits for the background when
// a digit follows the comma.
func skipColor(text string, i, size int, digit func(byte) bool) int {
	end := skipDigits(text, i+1, size, digit)
	if end == i+1 {
		return i
	}

	if end < len(text) && text[end] == ',' && end+1 < len(text) && digit(text[end+1]) {
		end = skipDigits(text, end+1, size, digit)
	}

	return end - 1
}

// skipDigits returns the index after up to size digits from start.
func skipDigits(text string, start, size int, digit func(byte) bool) int {
	end := start
	for end < len(text) && end-start < size && digit(text[end]) {
		end++
	}

	return end
}

func isDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func isHexDigit(c byte) bool {
	return isDigit(c) || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func isFormatCode(r rune) bool {
	switch r {
	case codeBold, codeColor, codeHexColor, codeMono, codeReverse, codeItalic, codeStrike, codeUnderline, codeReset:
		return true
	default:
		return false
	}
}

// markdownParser reads Markdown as the Matrix bridge does (helper.ParseMarkdown):
// CommonMark with strikethrough.
var markdownParser = goldmark.New(goldmark.WithExtensions(extension.Strikethrough)).Parser()

// toggleCodes are the codes that switch a style on and off, so they can be closed and
// opened again around a line break.
var toggleCodes = []byte{codeBold, codeItalic, codeUnderline, codeStrike, codeMono, codeReverse}

// formatReserve is room for closing and opening every style when a line is split.
var formatReserve = 2 * len(toggleCodes)

// markEdit replaces the Markdown at text[from:to] with an IRC code, if any, and text.
type markEdit struct {
	from, to int
	code     byte
	text     string
}

// markdownToIRC writes Markdown, read as the Matrix bridge reads it, for IRC. Bold,
// italic, strikethrough and code become IRC codes. A link becomes its text and its URL
// after a space, an image its URL, an autolink its URL; headings, quotes and code
// fences lose their marks and HTML tags are removed. Backslash escapes outside code
// show the character alone, as Matrix shows them. Everything else, list marks
// included, stays as written. Styles are closed before each line break.
func markdownToIRC(md string) string {
	source := []byte(md)
	doc := markdownParser.Parse(gtext.NewReader(source))

	var edits []markEdit

	cursor := 0

	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		found, status := nodeEdits(n, source, &cursor)
		edits = append(edits, found...)

		return status, nil
	})

	if len(edits) == 0 {
		return md
	}

	slices.SortStableFunc(edits, func(a, b markEdit) int { return cmp.Compare(a.from, b.from) })

	var out strings.Builder

	last := 0

	for _, e := range edits {
		// An edit inside text another edit has replaced already only adds what it writes.
		if e.from < last {
			if e.to <= last {
				continue
			}

			e.from = last
		}

		out.Write(source[last:e.from])

		if e.code != 0 {
			out.WriteByte(e.code)
		}

		out.WriteString(e.text)

		last = e.to
	}

	out.Write(source[last:])

	return strings.Join(carryFormatting(strings.Split(out.String(), "\n")), "\n")
}

// nodeEdits returns the edits for one node and whether to look inside it. cursor is
// where the text read so far ends, for nodes that don't record where they are.
func nodeEdits(n ast.Node, source []byte, cursor *int) ([]markEdit, ast.WalkStatus) {
	switch v := n.(type) {
	case *ast.CodeSpan:
		return codeSpanEdits(n, source), ast.WalkSkipChildren
	case *ast.Text:
		*cursor = max(*cursor, v.Segment.Stop)

		return escapeEdits(v, source), ast.WalkContinue
	case *ast.Link:
		return linkEdits(v, source), ast.WalkContinue
	case *ast.Image:
		return imageEdits(v, source), ast.WalkSkipChildren
	case *ast.AutoLink:
		var edits []markEdit

		edits, *cursor = autoLinkEdits(v, source, *cursor)

		return edits, ast.WalkSkipChildren
	case *ast.RawHTML:
		return rawHTMLEdits(v), ast.WalkSkipChildren
	case *ast.HTMLBlock:
		return htmlBlockEdits(v, source), ast.WalkSkipChildren
	case *ast.Heading:
		return headingEdits(v, source), ast.WalkContinue
	case *ast.FencedCodeBlock:
		return fenceEdits(v, source), ast.WalkSkipChildren
	case *ast.Blockquote:
		return quoteEdits(v, source), ast.WalkContinue
	default:
		return styleEdits(n, source), ast.WalkContinue
	}
}

// escapeEdits returns the edits removing the backslash of each CommonMark escape, a
// backslash before ASCII punctuation, in a text node.
func escapeEdits(t *ast.Text, source []byte) []markEdit {
	var edits []markEdit

	for i := t.Segment.Start; i < t.Segment.Stop-1; i++ {
		if source[i] != '\\' || !isASCIIPunct(source[i+1]) {
			continue
		}

		edits = append(edits, markEdit{from: i, to: i + 1})
		i++
	}

	return edits
}

func isASCIIPunct(c byte) bool {
	return strings.IndexByte("!\"#$%&'()*+,-./:;<=>?@[\\]^_`{|}~", c) >= 0
}

// styleCode returns the IRC code for an emphasis or strikethrough node.
func styleCode(n ast.Node) (byte, bool) {
	switch v := n.(type) {
	case *ast.Emphasis:
		if v.Level == 2 {
			return codeBold, true
		}

		return codeItalic, true
	case *extast.Strikethrough:
		return codeStrike, true
	default:
		return 0, false
	}
}

// styleEdits returns the edits replacing the marks of an emphasis or strikethrough
// node, or none when its marks can't be found in the source, such as around a link.
func styleEdits(n ast.Node, source []byte) []markEdit {
	code, ok := styleCode(n)
	if !ok {
		return nil
	}

	start, startOK := contentStart(n.FirstChild(), source)
	end, endOK := contentEnd(n.LastChild(), source)
	size := markSize(n, source, start)

	if !startOK || !endOK || size == 0 || start-size < 0 || end+size > len(source) {
		return nil
	}

	open, closing := source[start-size:start], source[end:end+size]
	if !isMarkRun(open) || !isMarkRun(closing) || open[0] != closing[0] {
		return nil
	}

	return []markEdit{{from: start - size, to: start, code: code}, {from: end, to: end + size, code: code}}
}

// markSize is the length of a node's mark, which ends at start in the source.
func markSize(n ast.Node, source []byte, start int) int {
	if v, ok := n.(*ast.Emphasis); ok {
		return v.Level
	}

	size := 0
	for size < 2 && start-size-1 >= 0 && source[start-size-1] == '~' {
		size++
	}

	return size
}

// isMarkRun reports whether mark is one emphasis or strikethrough character repeated.
func isMarkRun(mark []byte) bool {
	return len(mark) > 0 && strings.IndexByte("*_~", mark[0]) >= 0 &&
		strings.Count(string(mark), string(mark[0])) == len(mark)
}

// contentStart is where a node's text starts in the source, including the marks of
// styles and links inside it; false for nodes whose start isn't known.
func contentStart(n ast.Node, source []byte) (int, bool) {
	switch v := n.(type) {
	case nil:
		return 0, false
	case *ast.Text:
		return v.Segment.Start, true
	case *ast.Link, *ast.Image:
		start, _, _, ok := linkSpan(n, source)

		return start, ok
	}

	if _, ok := styleCode(n); !ok {
		return 0, false
	}

	start, ok := contentStart(n.FirstChild(), source)

	return start - markSize(n, source, start), ok
}

// contentEnd is where a node's text ends in the source, including the marks of styles
// and links inside it; false for nodes whose end isn't known.
func contentEnd(n ast.Node, source []byte) (int, bool) {
	switch v := n.(type) {
	case nil:
		return 0, false
	case *ast.Text:
		return v.Segment.Stop, true
	case *ast.Link, *ast.Image:
		_, _, end, ok := linkSpan(n, source)

		return end, ok
	}

	if _, ok := styleCode(n); !ok {
		return 0, false
	}

	start, startOK := contentStart(n.FirstChild(), source)
	end, ok := contentEnd(n.LastChild(), source)

	return end + markSize(n, source, start), ok && startOK
}

// codeSpanEdits returns the edits replacing a code span's backticks, and the space
// CommonMark strips next to them, with monospace codes.
func codeSpanEdits(n ast.Node, source []byte) []markEdit {
	first, firstOK := n.FirstChild().(*ast.Text)
	last, lastOK := n.LastChild().(*ast.Text)

	if !firstOK || !lastOK {
		return nil
	}

	from := first.Segment.Start
	if from > 0 && source[from-1] == ' ' {
		from--
	}

	ticks := 0
	for from-ticks-1 >= 0 && source[from-ticks-1] == '`' {
		ticks++
	}

	to := last.Segment.Stop
	if to < len(source) && source[to] == ' ' {
		to++
	}

	if ticks == 0 || to+ticks > len(source) || strings.Count(string(source[to:to+ticks]), "`") != ticks {
		return nil
	}

	return []markEdit{
		{from: from - ticks, to: first.Segment.Start, code: codeMono},
		{from: last.Segment.Stop, to: to + ticks, code: codeMono},
	}
}

// carryFormatting closes the styles still on at the end of each line and opens them
// again at the start of the next, as IRC clients start every line unformatted.
func carryFormatting(lines []string) []string {
	var active []byte

	out := make([]string, len(lines))

	for i, line := range lines {
		if line == "" {
			continue
		}

		opened := string(active)

		for j := range len(line) {
			switch c := line[j]; {
			case c == codeReset:
				active = active[:0]
			case slices.Contains(toggleCodes, c):
				if k := slices.Index(active, c); k >= 0 {
					active = slices.Delete(active, k, k+1)
				} else {
					active = append(active, c)
				}
			}
		}

		closing := slices.Clone(active)
		slices.Reverse(closing)
		out[i] = opened + line + string(closing)
	}

	return out
}
