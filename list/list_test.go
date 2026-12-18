package list

import "testing"

func TestAddAndCount(t *testing.T) {
	var l List[string]
	l.Add("apple")
	l.Add("banana")

	if got := l.Count(); got != 2 {
		t.Errorf("Count() = %d, want 2", got)
	}
	//t.Error("FAIL UNIT TEST")
}

func TestRemoveAt(t *testing.T) {
	var l List[string]
	l.Add("apple")
	l.Add("banana")

	if err := l.RemoveAt(0); err != nil {
		t.Fatalf("RemoveAt(0) returned error: %v", err)
	}
	if got := l.Get(0); got != "banana" {
		t.Errorf("Get(0) = %q, want banana", got)
	}
	if err := l.RemoveAt(5); err == nil {
		t.Error("RemoveAt(5) should return an error")
	}
}

func TestFilter(t *testing.T) {
	var l List[int]
	for _, n := range []int{1, 2, 3, 4} {
		l.Add(n)
	}

	even := l.Filter(func(n int) bool { return n%2 == 0 })
	if got := even.Count(); got != 2 {
		t.Errorf("Count() = %d, want 2", got)
	}
}