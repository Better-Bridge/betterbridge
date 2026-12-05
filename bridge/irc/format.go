package birc

import (
	"slices"
	"strings"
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
