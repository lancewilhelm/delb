package pdf

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

var errSyntax = errors.New("invalid PDF syntax")

type reference struct {
	id, generation int
}

type value struct {
	raw   []byte
	kind  byte
	text  string
	num   int
	ref   reference
	dict  map[string]value
	array []value
}

func (v value) isName(name string) bool { return v.kind == '/' && v.text == name }
func (v value) present() bool           { return v.kind != 0 && v.kind != 'n' }

type parser struct {
	data []byte
	pos  int
}

func space(b byte) bool {
	return b == 0 || b == 9 || b == 10 || b == 12 || b == 13 || b == 32
}

func delimiter(b byte) bool {
	return space(b) || strings.ContainsRune("()<>[]{}/%", rune(b))
}

func (p *parser) skip() {
	for p.pos < len(p.data) {
		switch b := p.data[p.pos]; {
		case space(b):
			p.pos++
		case b == '%':
			for p.pos < len(p.data) && p.data[p.pos] != '\r' && p.data[p.pos] != '\n' {
				p.pos++
			}
		default:
			return
		}
	}
}

func (p *parser) word() string {
	p.skip()
	start := p.pos
	for p.pos < len(p.data) && !delimiter(p.data[p.pos]) {
		p.pos++
	}
	return string(p.data[start:p.pos])
}

func (p *parser) take(token string) bool {
	p.skip()
	end := p.pos + len(token)
	if end > len(p.data) || string(p.data[p.pos:end]) != token {
		return false
	}
	if !delimiter(token[len(token)-1]) && end < len(p.data) && !delimiter(p.data[end]) {
		return false
	}
	p.pos = end
	return true
}

func (p *parser) integer() (int, error) {
	n, err := strconv.Atoi(p.word())
	if err != nil || n < 0 {
		return 0, errSyntax
	}
	return n, nil
}

func (p *parser) read(depth int) (value, error) {
	p.skip()
	start := p.pos
	if start >= len(p.data) || depth > 64 {
		return value{}, errSyntax
	}
	var v value
	var err error
	switch {
	case p.take("<<"):
		v.kind = 'd'
		v.dict = make(map[string]value)
		for !p.take(">>") {
			key, keyErr := p.readName()
			if keyErr != nil {
				return value{}, keyErr
			}
			if _, duplicate := v.dict[key]; duplicate {
				return value{}, errSyntax
			}
			item, err := p.read(depth + 1)
			if err != nil {
				return value{}, err
			}
			v.dict[key] = item
		}
	case p.take("["):
		v.kind = '['
		for !p.take("]") {
			item, err := p.read(depth + 1)
			if err != nil {
				return value{}, err
			}
			v.array = append(v.array, item)
		}
	case p.data[start] == '/':
		v.kind = '/'
		v.text, err = p.readName()
	case p.take("("):
		v.kind = 's'
		v.text, err = p.literal()
	case p.take("<"):
		v.kind = 's'
		v.text, err = p.hexString()
	default:
		token := p.word()
		switch token {
		case "null":
			v.kind = 'n'
		case "true", "false":
			v.kind = 'b'
		default:
			if v.num, err = strconv.Atoi(token); err != nil {
				if _, realErr := strconv.ParseFloat(token, 64); realErr != nil || !strings.Contains(token, ".") {
					return value{}, errSyntax
				}
				v.kind, err = 'f', nil
				break
			}
			v.kind = 'i'
			end := p.pos
			if v.num > 0 {
				gen, genErr := p.integer()
				if genErr == nil && gen <= 65535 && p.take("R") {
					v.kind, v.ref = 'r', reference{v.num, gen}
					break
				}
			}
			p.pos = end
		}
	}
	v.raw = p.data[start:p.pos]
	return v, err
}

func (p *parser) readName() (string, error) {
	if !p.take("/") {
		return "", errSyntax
	}
	start := p.pos
	for p.pos < len(p.data) && !delimiter(p.data[p.pos]) {
		p.pos++
	}
	raw := p.data[start:p.pos]
	if !bytes.ContainsRune(raw, '#') {
		return string(raw), nil
	}
	var out []byte
	for i := 0; i < len(raw); i++ {
		b := raw[i]
		if b == '#' {
			var decoded [1]byte
			if i+2 >= len(raw) {
				return "", errSyntax
			}
			if _, err := hex.Decode(decoded[:], raw[i+1:i+3]); err != nil {
				return "", errSyntax
			}
			b = decoded[0]
			i += 2
		}
		out = append(out, b)
	}
	return string(out), nil
}

func (p *parser) literal() (string, error) {
	var out []byte
	depth := 1
	for p.pos < len(p.data) {
		b := p.data[p.pos]
		p.pos++
		switch b {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return string(out), nil
			}
		case '\r':
			p.skipLF()
			b = '\n'
		case '\\':
			if p.pos == len(p.data) {
				return "", errSyntax
			}
			b = p.data[p.pos]
			p.pos++
			switch b {
			case 'n':
				b = '\n'
			case 'r':
				b = '\r'
			case 't':
				b = '\t'
			case 'b':
				b = '\b'
			case 'f':
				b = '\f'
			case '\r':
				p.skipLF()
				continue
			case '\n':
				continue
			default:
				if b >= '0' && b <= '7' {
					b -= '0'
					for i := 0; i < 2 && p.pos < len(p.data) && p.data[p.pos] >= '0' && p.data[p.pos] <= '7'; i++ {
						b = b*8 + p.data[p.pos] - '0'
						p.pos++
					}
				}
			}
		}
		out = append(out, b)
	}
	return "", errSyntax
}

func (p *parser) skipLF() {
	if p.pos < len(p.data) && p.data[p.pos] == '\n' {
		p.pos++
	}
}

func (p *parser) hexString() (string, error) {
	var digits []byte
	for p.pos < len(p.data) {
		b := p.data[p.pos]
		p.pos++
		if b == '>' {
			if len(digits)%2 != 0 {
				digits = append(digits, '0')
			}
			n, err := hex.Decode(digits, digits)
			if err != nil {
				return "", errSyntax
			}
			return string(digits[:n]), nil
		}
		if !space(b) {
			digits = append(digits, b)
		}
	}
	return "", errSyntax
}

func decodeText(s string) string {
	if strings.HasPrefix(s, "\xfe\xff") {
		words := make([]uint16, 0, len(s)/2-1)
		for i := 2; i+1 < len(s); i += 2 {
			words = append(words, uint16(s[i])<<8|uint16(s[i+1]))
		}
		return string(utf16.Decode(words))
	}
	if strings.HasPrefix(s, "\xef\xbb\xbf") {
		return strings.ToValidUTF8(s[3:], string(utf8.RuneError))
	}

	// ISO 32000-1 Annex D, positions that differ from ISO Latin-1.
	low := []rune("˘ˇˆ˙˝˛˚˜")
	high := []rune("•†‡…—–ƒ⁄‹›−‰„“”‘’‚™ﬁﬂŁŒŠŸŽıłœšž")
	var out strings.Builder
	for i := 0; i < len(s); i++ {
		b := s[i]
		switch {
		case b >= 0x18 && b <= 0x1f:
			out.WriteRune(low[b-0x18])
		case b >= 0x80 && b <= 0x9e:
			out.WriteRune(high[b-0x80])
		case b == 0xa0:
			out.WriteRune('€')
		default:
			out.WriteRune(rune(b))
		}
	}
	return out.String()
}
