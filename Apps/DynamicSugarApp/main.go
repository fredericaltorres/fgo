/*
	Dynamic Sugar App
*/
package main

import (
	DS "fgo/DynamicSugar"
	"fgo/trace"
	"fmt"
)

func main() {
	trace.Log("Starting Dynamic Sugar App")

	numbers := DS.List(1, 2, 3, 4, 5)
	trace.Log(fmt.Sprintf("List of integer: %v (len=%d)", numbers, len(numbers)))
}
