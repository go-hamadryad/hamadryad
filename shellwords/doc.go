// Package shellwords splits a command line into words the way a POSIX
// shell does, without expanding anything. Its output feeds cobra's SetArgs.
//
// The rules follow POSIX.1-2024 XCU 2.2 Quoting and 2.3 Token Recognition:
//
//   - unquoted space and tab separate words; a quoted empty string is an
//     empty word (2.3). CR, FF and VT are ordinary bytes;
//   - single quotes keep every character literal (2.2.2);
//   - inside double quotes a backslash escapes only $, backtick, ", \ and
//     newline (2.2.3); backslash-newline is removed; any other backslash
//     stays, with the next character;
//   - outside quotes a backslash makes the next character literal, and
//     backslash-newline is removed (2.2.1);
//   - adjacent quoted and unquoted parts join into one word.
//
// # What it is, and what it is not
//
// Split never expands. $NAME, globs and ~ come back literally, unlike sh,
// and nothing is executed. Split is not a validator for a string that will
// be handed to sh: it accepts $NAME, * and ~, which sh would expand.
//
// What Split does refuse is every construct that would make its WORD
// BOUNDARIES differ from sh's, so that the word list is never silently
// different from the one sh would read. Each is a *SyntaxError whose Offset
// is the byte offset of the offending byte (the opening quote of an
// unterminated quote, the trailing backslash):
//
//   - an unquoted | & ; < > ( ) (2.3 rule 6);
//   - an unquoted # at the start of a word, a comment in sh (2.3 rule 9);
//   - an unquoted newline, which ends the command in sh (2.3);
//   - $' (dollar-single-quotes, 2.2.4), ${ and $( (2.3 rule 5), and a
//     backquote, unquoted or inside double quotes. An escaped \$ or
//     backslash-backquote stays a literal, and so does everything inside
//     single quotes. A $ followed by anything else stays literal;
//   - an unterminated single or double quote, a trailing backslash, and a
//     NUL byte, which no argv can hold.
//
// Input longer than MaxInput bytes is refused with ErrTooLong before any
// work. Split runs in linear time. Bytes are not validated as UTF-8.
//
// # Memory
//
// The returned words are substrings of one buffer the size of the input,
// so keeping one short word keeps up to MaxInput bytes alive. Detach a word
// that outlives the call with strings.Clone.
package shellwords
