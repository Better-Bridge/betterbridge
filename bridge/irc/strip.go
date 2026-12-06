package birc

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/yuin/goldmark/ast"
)

// fenceChars start the fence lines of a fenced code block.
const fenceChars = "`~"

// htmlTag matches one HTML tag or comment on a line.
var htmlTag = regexp.MustCompile(`<!--.*?-->|</?[A-Za-z][^<>]*>`)

// lineStart returns where the line holding source[i] starts.
func lineStart(source []byte, i int) int {
	return bytes.LastIndexByte(source[:i], '\n') + 1
}

// lineEnd returns where the line holding source[i] ends: its newline, or the end.
func lineEnd(source []byte, i int) int {
	if end := bytes.IndexByte(source[i:], '\n'); end >= 0 {
		return i + end
	}

	return len(source)
}

// leafRange returns where the first text inside n starts and the last ends, taking an
// image inside n as a whole.
func leafRange(n ast.Node, source []byte) (int, int, bool) {
	first, last, found := 0, 0, false

	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		if img, ok := c.(*ast.Image); ok && c != n {
			if start, _, end, ok := linkSpan(img, source); ok {
				if !found {
					first = start
				}

				last, found = end, true
			}

			return ast.WalkSkipChildren, nil
		}

		if t, ok := c.(*ast.Text); ok {
			if !found {
				first = t.Segment.Start
			}

			last, found = t.Segment.Stop, true
		}

		return ast.WalkContinue, nil
	})

	return first, last, found
}

// linkSpan returns where a link or image starts ("[" or "!["), where its label ends
// ("]"), and where the whole link ends, after its destination or reference.
func linkSpan(n ast.Node, source []byte) (int, int, int, bool) {
	start := n.Pos()
	if start < 0 || start >= len(source) {
		return 0, 0, 0, false
	}

	labelEnd := start + 1
	if source[start] == '!' {
		labelEnd++
	}

	if _, last, ok := leafRange(n, source); ok {
		labelEnd = last
	}

	for labelEnd < len(source) && source[labelEnd] != ']' {
		if strings.IndexByte("*_~` ", source[labelEnd]) < 0 {
			return 0, 0, 0, false
		}

		labelEnd++
	}

	if labelEnd >= len(source) {
		return 0, 0, 0, false
	}

	end, ok := linkTail(source, labelEnd+1)

	return start, labelEnd, end, ok
}

// linkTail returns where the destination "(...)" or reference "[...]" that starts at i
// ends; i itself when there is none, as for a shortcut reference link.
func linkTail(source []byte, i int) (int, bool) {
	if i >= len(source) || (source[i] != '(' && source[i] != '[') {
		return i, true
	}

	closing := byte(')')
	if source[i] == '[' {
		closing = ']'
	}

	depth := 0

	for j := i; j < len(source); j++ {
		switch source[j] {
		case '\\':
			j++
		case source[i]:
			depth++
		case closing:
			depth--
			if depth == 0 {
				return j + 1, true
			}
		}
	}

	return 0, false
}

// nodeText returns the text inside n as written, escapes included.
func nodeText(n ast.Node, source []byte) string {
	var out bytes.Buffer

	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := c.(*ast.Text); ok && entering {
			out.Write(t.Segment.Value(source))
		}

		return ast.WalkContinue, nil
	})

	return out.String()
}

// linkEdits writes a link as its text and its URL after a space, or as the text alone
// when that is the URL or there is none.
func linkEdits(n *ast.Link, source []byte) []markEdit {
	start, labelEnd, end, ok := linkSpan(n, source)
	if !ok {
		return nil
	}

	url := string(n.Destination)
	tail := ""

	if url != "" && url != nodeText(n, source) {
		tail = " " + url
	}

	return []markEdit{{from: start, to: start + 1}, {from: labelEnd, to: end, text: tail}}
}

// imageEdits writes an image as its URL alone.
func imageEdits(n *ast.Image, source []byte) []markEdit {
	start, _, end, ok := linkSpan(n, source)
	if !ok {
		return nil
	}

	return []markEdit{{from: start, to: end, text: string(n.Destination)}}
}

// autoLinkEdits removes the angle brackets of an autolink, looked for from cursor on.
func autoLinkEdits(n *ast.AutoLink, source []byte, cursor int) ([]markEdit, int) {
	written := append(append([]byte{'<'}, n.Label(source)...), '>')

	at := bytes.Index(source[cursor:], written)
	if at < 0 {
		return nil, cursor
	}

	start := cursor + at
	end := start + len(written)

	return []markEdit{{from: start, to: start + 1}, {from: end - 1, to: end}}, end
}

// rawHTMLEdits removes an inline HTML tag.
func rawHTMLEdits(n *ast.RawHTML) []markEdit {
	var edits []markEdit

	for i := range n.Segments.Len() {
		s := n.Segments.At(i)
		edits = append(edits, markEdit{from: s.Start, to: s.Stop})
	}

	return edits
}

// htmlBlockEdits removes the HTML tags in an HTML block and keeps the text around them.
func htmlBlockEdits(n *ast.HTMLBlock, source []byte) []markEdit {
	var edits []markEdit

	lines := n.Lines()
	segments := make([][2]int, 0, lines.Len()+1)

	for i := range lines.Len() {
		segments = append(segments, [2]int{lines.At(i).Start, lines.At(i).Stop})
	}

	if n.HasClosure() {
		segments = append(segments, [2]int{n.ClosureLine.Start, n.ClosureLine.Stop})
	}

	for _, s := range segments {
		for _, m := range htmlTag.FindAllIndex(source[s[0]:s[1]], -1) {
			edits = append(edits, markEdit{from: s[0] + m[0], to: s[0] + m[1]})
		}
	}

	return edits
}

// headingEdits removes the "#" marks of an ATX heading, or the underline of a setext
// heading, and keeps whatever list or quote marks come before them.
func headingEdits(n *ast.Heading, source []byte) []markEdit {
	lines := n.Lines()
	if lines.Len() == 0 {
		return nil
	}

	first, last := lines.At(0), lines.At(lines.Len()-1)
	start := lineStart(source, first.Start)

	if hash := bytes.IndexByte(source[start:first.Start], '#'); hash >= 0 {
		edits := []markEdit{{from: start + hash, to: first.Start}}

		end := lineEnd(source, first.Start)
		if closing := source[first.Stop:end]; len(bytes.Trim(closing, " #")) == 0 && len(closing) > 0 {
			edits = append(edits, markEdit{from: first.Stop, to: end})
		}

		return edits
	}

	newline := lineEnd(source, last.Start)
	if newline >= len(source) {
		return nil
	}

	end := lineEnd(source, newline+1)
	if underline := bytes.TrimLeft(source[newline+1:end], " >"); len(bytes.Trim(underline, "=- \t")) != 0 {
		return nil
	}

	return []markEdit{{from: newline, to: end}}
}

// fenceEdits replaces the fence lines of a fenced code block with monospace codes.
func fenceEdits(n *ast.FencedCodeBlock, source []byte) []markEdit {
	lines := n.Lines()
	if lines.Len() == 0 {
		return nil
	}

	contentLine := lineStart(source, lines.At(0).Start)
	if contentLine == 0 {
		return nil
	}

	openStart := lineStart(source, contentLine-1)
	fence := bytes.IndexAny(source[openStart:contentLine], fenceChars)

	if fence < 0 {
		return nil
	}

	edits := []markEdit{{from: openStart + fence, to: contentLine, code: codeMono}}

	newline := lineEnd(source, lines.At(lines.Len()-1).Start)
	if newline >= len(source) {
		return append(edits, markEdit{from: len(source), to: len(source), code: codeMono})
	}

	end := lineEnd(source, newline+1)
	if closing := bytes.TrimLeft(source[newline+1:end], " >"); len(closing) > 0 &&
		strings.IndexByte(fenceChars, closing[0]) >= 0 {
		return append(edits, markEdit{from: newline, to: end, code: codeMono})
	}

	return append(edits, markEdit{from: newline, to: newline, code: codeMono})
}

// quoteEdits removes the ">" marks at the start of every line of a quote that isn't
// inside another quote, nested quotes included, and keeps the list marks after them.
func quoteEdits(n *ast.Blockquote, source []byte) []markEdit {
	for p := n.Parent(); p != nil; p = p.Parent() {
		if _, ok := p.(*ast.Blockquote); ok {
			return nil
		}
	}

	first, last, ok := quoteRange(n, source)
	if !ok {
		return nil
	}

	var edits []markEdit

	for start := first; start <= last && start < len(source); start = lineEnd(source, start) + 1 {
		if end := quoteMarksEnd(source, start); end > start {
			edits = append(edits, markEdit{from: start, to: end})
		}
	}

	return edits
}

// quoteRange returns where the first line of a quote starts and the last ends. Lines
// next to the quote's content that start with ">" belong to it too, such as its code
// fences and lines with only a ">".
func quoteRange(n *ast.Blockquote, source []byte) (int, int, bool) {
	first, last, ok := blockRange(n)
	if !ok {
		return 0, 0, false
	}

	first = lineStart(source, first)
	for first > 0 && isQuoteLine(source, lineStart(source, first-1)) {
		first = lineStart(source, first-1)
	}

	for end := lineEnd(source, last); end < len(source) && isQuoteLine(source, end+1); end = lineEnd(source, end+1) {
		last = end + 1
	}

	return first, last, true
}

// quoteMarksEnd returns where the ">" marks at the line start, each with up to three
// spaces before it and one after it, end; start itself when there are none.
func quoteMarksEnd(source []byte, start int) int {
	end := start

	for {
		j := end
		for j < len(source) && j-end < 3 && source[j] == ' ' {
			j++
		}

		if j >= len(source) || source[j] != '>' {
			return end
		}

		end = j + 1
		if end < len(source) && source[end] == ' ' {
			end++
		}
	}
}

// isQuoteLine reports whether the line starting at start begins with a ">" mark.
func isQuoteLine(source []byte, start int) bool {
	line := bytes.TrimLeft(source[start:lineEnd(source, start)], " ")

	return len(line) > 0 && line[0] == '>'
}

// blockRange returns where the first line inside n starts and the last ends.
func blockRange(n ast.Node) (int, int, bool) {
	first, last, found := 0, 0, false

	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}

		if c.Type() == ast.TypeBlock {
			lines := c.Lines()
			for i := range lines.Len() {
				s := lines.At(i)
				if !found || s.Start < first {
					first = s.Start
				}

				last, found = max(last, s.Stop), true
			}
		}

		return ast.WalkContinue, nil
	})

	return first, last, found
}
