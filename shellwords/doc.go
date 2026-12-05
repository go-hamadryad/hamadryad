// Package shellwords splits a command line into words the way a POSIX
// shell does, without expanding anything. Its output feeds cobra's SetArgs.
//
// The rules follow POSIX.1-2024 XCU 2.2 Quoting and 2.3 Token Recognition:
//
//   - unquoted space, tab and newline separate words; a quoted empty string
//     is an empty word (2.3);
//   - single quotes keep every character literal (2.2.2);
//   - inside double quotes a backslash escapes only $, backtick, ", \ and
//     newline (2.2.3); backslash-newline is removed; any other backslash
//     stays, with the next character;
//   - outside quotes a backslash makes the next character literal, and
//     backslash-newline is removed (2.2.1);
//   - adjacent quoted and unquoted parts join into one word.
//
// Nothing is expanded: $VAR, ${...}, $(...), backticks, globs and ~ stay
// literal bytes, and nothing is executed. Input that sh would read
// differently is refused with a *SyntaxError instead of being guessed: an
// unquoted | & ; < > ( ), an unquoted # at the start of a word (2.3 rule 9,
// a comment), an unterminated quote, a trailing backslash, and a NUL byte.
//
// Input longer than MaxInput bytes is refused with ErrTooLong before any
// work. Split runs in linear time. Bytes are not validated as UTF-8.
package shellwords
