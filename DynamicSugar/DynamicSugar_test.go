package DynamicSugar

import (
	"reflect"
	"testing"
)

func TestList_Ints(t *testing.T) {
	got := List(1, 2, 3)
	want := []int{1, 2, 3}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("List(1, 2, 3) = %v, want %v", got, want)
	}
}

func TestList_Strings(t *testing.T) {
	got := List("a", "b", "c")
	want := []string{"a", "b", "c"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf(`List("a", "b", "c") = %v, want %v`, got, want)
	}
}

func TestList_SingleValue(t *testing.T) {
	got := List(42)
	if len(got) != 1 || got[0] != 42 {
		t.Errorf("List(42) = %v, want [42]", got)
	}
}

func TestList_NoArgs_ReturnsEmptyNonNil(t *testing.T) {
	got := List[int]()
	if got == nil {
		t.Fatal("List[int]() returned nil, want empty non-nil slice")
	}
	if len(got) != 0 {
		t.Errorf("List[int]() has length %d, want 0", len(got))
	}
}

func TestList_PreservesOrderAndDuplicates(t *testing.T) {
	got := List(3, 1, 3, 2)
	want := []int{3, 1, 3, 2}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("List(3, 1, 3, 2) = %v, want %v", got, want)
	}
}

func TestList_SpreadSlice_ReturnsCopy(t *testing.T) {
	src := []int{1, 2, 3}
	got := List(src...)

	got[0] = 100
	if src[0] != 1 {
		t.Errorf("modifying result changed source: src[0] = %d, want 1", src[0])
	}

	src[1] = 200
	if got[1] != 2 {
		t.Errorf("modifying source changed result: got[1] = %d, want 2", got[1])
	}
}

func TestList_Structs(t *testing.T) {
	type person struct {
		Name string
		Age  int
	}
	got := List(person{"Ann", 30}, person{"Bob", 40})
	want := []person{{"Ann", 30}, {"Bob", 40}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("List(structs) = %v, want %v", got, want)
	}
}
