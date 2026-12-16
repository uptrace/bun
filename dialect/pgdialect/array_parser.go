package pgdialect

import (
	"bytes"
	"fmt"
	"io"
)

type arrayParser struct {
	p pgparser

	elem []byte
	err  error

	// quoted reports whether the current element was written as a quoted
	// string. An unquoted NULL is an empty element that is not quoted, so
	// consumers that must tell it apart from a quoted empty string use IsNull.
	// The element itself may be nil or an empty slice for a quoted empty
	// string, depending on whether the reusable substring buffer had grown.
	quoted bool

	isJson bool

	// textElems reports that the elements are text, as in text[] or
	// varchar[]. PostgreSQL leaves such an element unquoted unless it is
	// empty, NULL, or contains a delimiter, brace, quote, backslash or white
	// space, so an element like (555)123-4567 or ]x arrives unquoted and must
	// be read up to the next delimiter rather than as a range.
	textElems bool
}

func newArrayParser(b []byte) *arrayParser {
	p := new(arrayParser)

	if len(b) > 0 && b[0] == 'n' {
		p.p.Reset(nil)
		return p
	}

	if len(b) < 2 || (b[0] != '{' && b[0] != '[') || (b[len(b)-1] != '}' && b[len(b)-1] != ']') {
		p.err = fmt.Errorf("pgdialect: can't parse array: %q", b)
		return p
	}
	p.isJson = b[0] == '['

	p.p.Reset(b[1 : len(b)-1])
	return p
}

// newTextArrayParser returns a parser for an array of text elements. Unquoted
// elements in the PostgreSQL array format are read as plain literals, even when
// they start with a bracket or parenthesis.
func newTextArrayParser(b []byte) *arrayParser {
	p := newArrayParser(b)
	p.textElems = !p.isJson
	return p
}

func (p *arrayParser) Next() bool {
	if p.err != nil {
		return false
	}
	p.err = p.readNext()
	return p.err == nil
}

func (p *arrayParser) Err() error {
	if p.err != io.EOF {
		return p.err
	}
	return nil
}

func (p *arrayParser) Elem() []byte {
	return p.elem
}

// IsNull reports whether the current element is an unquoted NULL, as opposed to
// a quoted string, which may be empty.
func (p *arrayParser) IsNull() bool {
	return p.elem == nil && !p.quoted
}

func (p *arrayParser) readNext() error {
	ch := p.p.Read()
	if ch == 0 {
		return io.EOF
	}

	p.quoted = false

	switch ch {
	case '}':
		return io.EOF
	case ']':
		if !p.textElems {
			return io.EOF
		}
	case '"':
		var b []byte
		var err error
		if p.textElems {
			b, err = p.p.ReadUnescapedSubstring(ch)
		} else {
			b, err = p.p.ReadSubstring(ch)
		}
		if err != nil {
			return err
		}

		if p.p.Peek() == ',' {
			p.p.Advance()
		}

		p.quoted = true
		p.elem = b
		return nil
	case '[', '(':
		if p.textElems {
			break
		}

		rng, err := p.p.ReadRange(ch)
		if err != nil {
			return err
		}

		if p.p.Peek() == ',' {
			p.p.Advance()
		}

		p.elem = rng
		return nil
	case '{':
		if !p.isJson {
			break
		}

		json, err := p.p.ReadJSON()
		if err != nil {
			return err
		}

		for {
			if p.p.Peek() == ',' || p.p.Peek() == ' ' {
				p.p.Advance()
			} else {
				break
			}
		}

		p.elem = json
		return nil
	}

	lit := p.p.ReadLiteral(ch)
	if bytes.Equal(lit, []byte("NULL")) {
		lit = nil
	}

	if p.p.Peek() == ',' {
		p.p.Advance()
	}

	p.elem = lit
	return nil
}
