/*
	Dynamic Sugar App
*/
package main

import (
	DS "fgo/DynamicSugar"
	"fgo/trace"
	"fmt"
)

// Class Person with Run
type Person struct {
	LastName    string
	Age 		int
}
func (this *Person) Run() string {

	trace.Log(fmt.Sprintf("Running %s", this.LastName))
	return "ok";
}

type Vertex struct {
	Lat, Long float64
}

func main() {

	trace.Log("Starting Dynamic Sugar App");
	numbers := DS.List(1, 2, 3, 4, 5);
	trace.Log(fmt.Sprintf("List of integer: %v (len=%d)", numbers, len(numbers)));

	// ToDictionary: struct fields as a map[string]any
	person := Person{ "torres", 64 };
	for name, value := range DS.ToDictionary(person) {
		trace.Log(fmt.Sprintf("%s = %v", name, value));
	}

	trace.TraceDictionary(DS.ToDictionary(person), "person > ToDictionary > TraceDictionary");

	var m = make(map[string]Vertex);
	m["Bell Labs"] = Vertex{ 40.68433, -74.39967 };
	fmt.Println(m["Bell Labs"]);

	var mi = make(map[int]Vertex);
	mi[1] = Vertex{ 40.68433, -74.39967 };
	mi[1] = m["Bell Labs"];
	fmt.Println(mi[1]);

	var toto = struct { FirstName string; LastName string } { FirstName: "John", LastName: "Smith" };
	//trace.TraceDictionary(DS.ToDictionary(toto));
	trace.TraceObject(toto, "tutu");
	trace.TraceObject(toto);
}


/*

var m = make(map[string]Vertex)
m["Bell Labs"] = Vertex{ 40.68433, -74.39967 };
fmt.Println(m["Bell Labs"])

	var person = Person { "torres", 64 };
	trace.Log(fmt.Sprintf("[%v]", person))

	var result = person.Run();
	trace.Log(result);

	var pow = make([]int, 10);
	for i := range pow {
		pow[i] = 1 << uint(i); // == 2**i
		fmt.Printf("%d\n", pow[i]);
	}
	for _, value := range pow {
		fmt.Printf("%d\n", value);
	}
*/
