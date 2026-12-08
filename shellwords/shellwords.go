package shellwords

import (
	"errors"
	"strconv"
	"strings"
)

// MaxInput is the longest input, in bytes, that Split accepts.
const MaxInput = 1 << 20

// ErrTooLong is returned by Split for an input longer than MaxInput.
var ErrTooLong = errors.New("shellwords: input longer than MaxInput")

// SyntaxError reports input that sh would not read as plain words.
// Offset is the byte offset of the offending character: the opening quote
// of an unterminated quotation, the trailing backslash, the operator, the
// comment-starting '#', or the NUL byte.
type SyntaxError struct {
	Offset int
	Msg    string
}

func (e *SyntaxError) Error() string {
	return "shellwords: " + e.Msg + " at offset " + strconv.Itoa(e.Offset)
}

// Split splits s into words the way a POSIX shell would, without any
// expansion. See the package documentation for the contract.
func Split(s string) ([]string, error) {
	if len(s) > MaxInput {
		return nil, ErrTooLong
	}
	var sb strings.Builder
	sb.Grow(len(s))
	var ends []int
	inWord := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case 0:
			return nil, &SyntaxError{i, "NUL byte"}
		case ' ', '\t':
			if inWord {
				ends = append(ends, sb.Len())
				inWord = false
			}
		case '\n': // XCU 2.3: an unquoted newline ends the command in sh
			return nil, &SyntaxError{i, "unquoted newline (ends the command in sh)"}
		case '`': // XCU 2.3 rule 5
			return nil, &SyntaxError{i, "unquoted backquote (command substitution in sh)"}
		case '$':
			if n, bad := dollarOpens(s, i, false); bad {
				return nil, &SyntaxError{i, "unquoted $" + string(n) + " (XCU 2.2.4, 2.3 rule 5)"}
			}
			sb.WriteByte(c)
			inWord = true
		case '|', '&', ';', '<', '>', '(', ')':
			return nil, &SyntaxError{i, "unquoted operator " + strconv.QuoteRune(rune(c))}
		case '#':
			if !inWord {
				return nil, &SyntaxError{i, "unquoted # at the start of a word (a comment in sh)"}
			}
			sb.WriteByte(c)
		case '\\': // POSIX.1-2024 XCU 2.2.1
			if i+1 == len(s) {
				return nil, &SyntaxError{i, "trailing backslash"}
			}
			i++
			if s[i] == 0 {
				return nil, &SyntaxError{i, "NUL byte"}
			}
			if s[i] != '\n' {
				sb.WriteByte(s[i])
				inWord = true
			}
		case '\'': // XCU 2.2.2
			j := strings.IndexByte(s[i+1:], '\'')
			if j < 0 {
				return nil, &SyntaxError{i, "unterminated single quote"}
			}
			body := s[i+1 : i+1+j]
			if strings.IndexByte(body, 0) >= 0 {
				return nil, &SyntaxError{i + 1 + strings.IndexByte(body, 0), "NUL byte"}
			}
			sb.WriteString(body)
			inWord = true
			i += j + 1
		case '"': // XCU 2.2.3
			start := i
			i++
			for {
				if i >= len(s) {
					return nil, &SyntaxError{start, "unterminated double quote"}
				}
				d := s[i]
				if d == '"' {
					break
				}
				if d == 0 {
					return nil, &SyntaxError{i, "NUL byte"}
				}
				if d == '`' {
					return nil, &SyntaxError{i, "backquote in double quotes (command substitution in sh)"}
				}
				if d == '$' {
					if n, bad := dollarOpens(s, i, true); bad {
						return nil, &SyntaxError{i, "$" + string(n) + " in double quotes (XCU 2.2.4, 2.3 rule 5)"}
					}
				}
				if d == '\\' && i+1 < len(s) {
					switch n := s[i+1]; n {
					case '$', '`', '"', '\\':
						sb.WriteByte(n)
						i += 2
						continue
					case '\n':
						i += 2
						continue
					}
				}
				sb.WriteByte(d)
				i++
			}
			inWord = true
		default:
			sb.WriteByte(c)
			inWord = true
		}
	}
	if inWord {
		ends = append(ends, sb.Len())
	}
	all := sb.String()
	words := make([]string, len(ends))
	prev := 0
	for k, e := range ends {
		words[k] = all[prev:e]
		prev = e
	}
	return words, nil
}

// nextSignificant returns the first byte of s at or after j once every
// backslash-newline pair is removed (XCU 2.2.1: sh removes them before it
// tokenises). ok is false at the end of the input. Every decision that looks at
// a neighbouring byte goes through it. (It once also returned the byte's offset;
// its only caller never read it, so it is gone.)
func nextSignificant(s string, j int) (c byte, ok bool) {
	for j < len(s) {
		if s[j] == '\\' && j+1 < len(s) && s[j+1] == '\n' {
			j += 2
			continue
		}
		return s[j], true
	}
	return 0, false
}

// dollarOpens reports whether the $ at s[i] opens a dollar-single-quote, a
// parameter expansion with braces or a command substitution, and which byte
// follows it. Unquoted, $" (locale quoting in bash) is refused too; inside
// double quotes a $ before the closing quote is a plain dollar, and $' is
// refused although sh reads it literally there (conservative).
func dollarOpens(s string, i int, quoted bool) (byte, bool) {
	c, ok := nextSignificant(s, i+1)
	return c, ok && (c == '\'' || c == '{' || c == '(' || (c == '"' && !quoted))
}

// bare reports whether w can be written without quotes: it is not empty
// and holds only characters of [A-Za-z0-9_@%+:,./-] (not =, which makes a
// first word an assignment to sh).
func bare(w string) bool {
	if w == "" {
		return false
	}
	for i := 0; i < len(w); i++ {
		c := w[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.IndexByte("_@%+:,./-", c) >= 0:
		default:
			return false
		}
	}
	return true
}

// Join writes each word as sh would need it, and joins them with a space,
// so that Split(Join(w)) equals w for any w without a NUL byte. A word of
// [A-Za-z0-9_@%+:,./-] stays bare; the empty word becomes two single
// quotes; any other word is single-quoted, an embedded single quote being
// written close-quote, backslash-quote, open-quote.
func Join(words []string) string {
	n := len(words)
	for _, w := range words {
		n += len(w) + 2 + 3*strings.Count(w, "'")
	}
	var sb strings.Builder
	sb.Grow(n)
	for i, w := range words {
		if i > 0 {
			sb.WriteByte(' ')
		}
		if bare(w) {
			sb.WriteString(w)
			continue
		}
		sb.WriteByte('\'')
		for {
			j := strings.IndexByte(w, '\'')
			if j < 0 {
				break
			}
			sb.WriteString(w[:j])
			sb.WriteString(`'\''`)
			w = w[j+1:]
		}
		sb.WriteString(w)
		sb.WriteByte('\'')
	}
	return sb.String()
}
