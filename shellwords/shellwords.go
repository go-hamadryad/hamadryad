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
		case ' ', '\t', '\n':
			if inWord {
				ends = append(ends, sb.Len())
				inWord = false
			}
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

// Join quotes each word with single quotes (an embedded single quote is
// written close-quote, backslash-quote, open-quote) and joins them with a space, so that Split(Join(w)) equals w for
// any w without a NUL byte.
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
