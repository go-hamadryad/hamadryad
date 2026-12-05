package shellwords_test

import (
	"fmt"

	"github.com/go-hamadryad/hamadryad/shellwords"
)

func Example_split() {
	words, err := shellwords.Split(`--exclude "Library/Application Support" a"b c"'d'`)
	fmt.Printf("%q %v\n", words, err)

	_, err = shellwords.Split(`ls | wc`)
	fmt.Println(err)
	// Output:
	// ["--exclude" "Library/Application Support" "ab cd"] <nil>
	// shellwords: unquoted operator '|' at offset 3
}

func Example_join() {
	line := shellwords.Join([]string{"echo", "it's here", ""})
	fmt.Println(line)
	words, _ := shellwords.Split(line)
	fmt.Printf("%q\n", words)
	// Output:
	// 'echo' 'it'\''s here' ''
	// ["echo" "it's here" ""]
}
