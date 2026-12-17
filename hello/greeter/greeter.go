package greeter

import (
	"fmt"
	"strings"
)

func SayHello(name string) {
	fmt.Println("Hello,", name)
}

// PrintWords displays each word in the list.
func PrintWords(words []string) {
	for i, w := range words {
		fmt.Printf("%d: %s\n", i, w)
	}
}

// JoinWords is like string.Join(", ", list) in C#.
func JoinWords(words []string) string {
	return strings.Join(words, ", ")
}