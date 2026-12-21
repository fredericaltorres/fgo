// package main

// //import "hello/greeter"
// import "hello/list"

// func main() {
// 	var words = []string{"apple", "banana", "tutu"}   // new List<string> { "apple", "banana" }
// 	words = append(words, "cherry")        // list.Add("cherry")

// 	// greeter.PrintWords(words)
// 	// println(greeter.JoinWords(words))

// 	// for _, w := range words {
// 	// 	println(w)		
// 	// }

// 	ExampleList()
// }
package main

import ("fmt"; "strings"; "fgo/list"; "fgo/console"; "fgo/trace";)

func main() {
	trace.Log("Starting hello go");
	Console.WriteLine("Starting hello go");
	Console.WriteLinef("number: %d",1);

	var names list.List[string];
	names.Add(`ap\ple`);
	names.Add("banana");

	fmt.Println(names.Count());// 2
	fmt.Println(names.Get(0)); // apple
	names.Add("cherry");

	var startsWithB = names.Filter(func(s string) bool {
		return strings.HasPrefix(s, "b")
	});
	fmt.Println(startsWithB.Count()); // 1

	if err := names.RemoveAt(0); err != nil {
		fmt.Println(err);
	}
	fmt.Println(names.Get(0));

	Console.WriteLine("Hello from Console!");
}