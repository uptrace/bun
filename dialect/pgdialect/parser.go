package pgdialect

import (
	"bytes"
	"encoding/hex"

	"github.com/uptrace/bun/internal/parser"
)

type pgparser struct {
	parser.Parser
	buf []byte
}

func newParser(b []byte) *pgparser {
	p := new(pgparser)
	p.Reset(b)
	return p
}

func (p *pgparser) ReadLiteral(ch byte) []byte {
	p.Unread()
	lit, _ := p.ReadSep(',')
	return lit
}

// ReadUnescapedSubstring reads a quoted string and returns its text as is.
// It is used for hstore keys and values and for text array elements.
func (p *pgparser) ReadUnescapedSubstring(ch byte) ([]byte, error) {
	return p.readSubstring(ch, false)
}

// ReadSubstring reads a quoted array element. An element that starts with \x
// is decoded as bytea hex output.
func (p *pgparser) ReadSubstring(ch byte) ([]byte, error) {
	return p.readSubstring(ch, true)
}

func (p *pgparser) readSubstring(ch byte, decodeHex bool) ([]byte, error) {
	ch, err := p.ReadByte()
	if err != nil {
		return nil, err
	}

	p.buf = p.buf[:0]
	for {
		if ch == '"' {
			break
		}

		next, err := p.ReadByte()
		if err != nil {
			return nil, err
		}

		if ch == '\\' {
			switch next {
			case '\\', '"':
				p.buf = append(p.buf, next)

				ch, err = p.ReadByte()
				if err != nil {
					return nil, err
				}
			default:
				p.buf = append(p.buf, '\\')
				ch = next
			}
			continue
		}

		p.buf = append(p.buf, ch)
		ch = next
	}

	// Only array elements can be bytea. hstore keys and values and text
	// array elements are always text, so a leading \x there is part of the
	// string.
	if decodeHex && bytes.HasPrefix(p.buf, []byte("\\x")) && len(p.buf)%2 == 0 {
		data := p.buf[2:]
		buf := make([]byte, hex.DecodedLen(len(data)))
		n, err := hex.Decode(buf, data)
		if err != nil {
			return nil, err
		}
		return buf[:n], nil
	}

	return p.buf, nil
}

func (p *pgparser) ReadRange(ch byte) ([]byte, error) {
	p.buf = p.buf[:0]
	p.buf = append(p.buf, ch)

	var quoted bool
	for p.Valid() {
		ch = p.Read()
		p.buf = append(p.buf, ch)
		switch ch {
		case '\\':
			if p.Valid() {
				p.buf = append(p.buf, p.Read())
			}
		case '"':
			// A doubled quote inside a bound toggles twice, preserving the quoted state.
			quoted = !quoted
		case ']', ')':
			if !quoted {
				return p.buf, nil
			}
		}
	}

	return p.buf, nil
}

func (p *pgparser) ReadJSON() ([]byte, error) {
	p.Unread()

	c, err := p.ReadByte()
	if err != nil {
		return nil, err
	}

	p.buf = p.buf[:0]

	depth := 0
	for {
		switch c {
		case '{':
			depth++
		case '}':
			depth--
		}

		p.buf = append(p.buf, c)

		if depth == 0 {
			break
		}

		next, err := p.ReadByte()
		if err != nil {
			return nil, err
		}

		c = next
	}

	return p.buf, nil
}
