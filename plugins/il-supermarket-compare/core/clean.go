package core

import (
	"bufio"
	"bytes"
	"io"
	"strconv"
	"unicode/utf8"
)

// cleanReader repairs what would otherwise stop the XML decoder partway through a chain's file,
// losing every row after it: control characters, references to them, stray windows-1255 bytes in a
// UTF-8 file and a bare "<" in a product name.
type cleanReader struct {
	r     *bufio.Reader
	out   []byte // repaired bytes not yet handed over
	err   error  // the source's error, kept so a truncated file is never mistaken for a whole one
	cdata bool
}

func clean(r *bufio.Reader) io.Reader { return &cleanReader{r: r} }

func (c *cleanReader) Read(p []byte) (int, error) {
	n := 0
	for n < len(p) {
		if len(c.out) > 0 {
			m := copy(p[n:], c.out)
			c.out, n = c.out[m:], n+m
			continue
		}
		if c.err != nil {
			break
		}
		b, err := c.r.ReadByte()
		if err != nil {
			c.err = err
			break
		}
		switch {
		case b >= 0x80:
			c.high(b)
		case b < 0x20 && b != '\t' && b != '\n' && b != '\r':
			// not allowed in XML at all
		case c.cdata:
			if b == ']' && c.ahead("]>") {
				c.cdata = false
			}
			p[n] = b
			n++
		case b == '<':
			c.tagOpen()
		case b == '&' && c.badReference():
		default:
			p[n] = b
			n++
		}
	}
	if n == 0 {
		return 0, c.err
	}
	return n, nil
}

func (c *cleanReader) ahead(s string) bool {
	b, _ := c.r.Peek(len(s))
	return string(b) == s
}

// high copies a multi-byte UTF-8 character, or reads a lone byte as windows-1255.
func (c *cleanReader) high(b byte) {
	c.r.UnreadByte()
	head, _ := c.r.Peek(utf8.UTFMax)
	r, size := utf8.DecodeRune(head)
	if r == utf8.RuneError && size == 1 {
		r = cp1255(b)
	}
	c.r.Discard(size)
	if r != 0xFFFE && r != 0xFFFF {
		c.out = utf8.AppendRune(c.out[:0], r)
	}
}

func cp1255(b byte) rune {
	switch {
	case b >= 0xE0 && b <= 0xFA:
		return 'א' + rune(b-0xE0)
	case b == 0x91 || b == 0x92:
		return '\''
	case b == 0x93 || b == 0x94:
		return '"'
	case b == 0x96 || b == 0x97:
		return '-'
	}
	return ' '
}

// tagOpen keeps a "<" that starts a tag and escapes one that cannot (all tag names here are ASCII).
func (c *cleanReader) tagOpen() {
	next, _ := c.r.Peek(1)
	if len(next) == 1 {
		x := next[0]
		if x == '/' || x == '?' || x == '!' || x == '_' || x >= 'a' && x <= 'z' || x >= 'A' && x <= 'Z' {
			c.cdata = c.ahead("![CDATA[")
			c.out = append(c.out[:0], '<')
			return
		}
	}
	c.out = append(c.out[:0], "&lt;"...)
}

// badReference drops "&#…;" when it names a character XML does not allow.
func (c *cleanReader) badReference() bool {
	b, _ := c.r.Peek(12)
	end := bytes.IndexByte(b, ';')
	if end < 2 || b[0] != '#' {
		return false
	}
	num, base := b[1:end], 10
	if num[0] == 'x' || num[0] == 'X' {
		num, base = num[1:], 16
	}
	v, err := strconv.ParseInt(string(num), base, 64)
	if err != nil {
		return false
	}
	ok := v == 9 || v == 10 || v == 13 || v >= 0x20 && v <= 0xD7FF || v >= 0xE000 && v <= 0xFFFD || v >= 0x10000 && v <= 0x10FFFF
	if !ok {
		c.r.Discard(end + 1)
	}
	return !ok
}
