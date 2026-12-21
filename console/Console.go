package Console

import (
	"fmt"
)

// WriteLine prints the given text to standard output followed by a newline.
func WriteLine(text string) {
	fmt.Println(text)
}

// WriteLinef formats according to a format specifier (like fmt.Printf) and
// prints the result to standard output followed by a newline.
//
//	WriteLinef("Hello %s, you are %d", name, age)
func WriteLinef(format string, args ...any) {
	fmt.Printf(format+"\n", args...)
}

