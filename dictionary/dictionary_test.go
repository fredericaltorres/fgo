package dictionary

import "testing"

func TestDictionary(t *testing.T) {
	d := New[string, int]()
	if err := d.Add("a", 1); err != nil {
		t.Fatal(err)
	}
	if err := d.Add("a", 2); err == nil {
		t.Fatal("expected duplicate key error")
	}
	d.Set("b", 2)
	d.Set("a", 10)
	if v, err := d.Get("a"); err != nil || v != 10 {
		t.Fatalf("got %d, %v", v, err)
	}
	if _, err := d.Get("zzz"); err == nil {
		t.Fatal("expected not found error")
	}
	if d.Count() != 2 || !d.ContainsKey("b") {
		t.Fatal("bad count or ContainsKey")
	}
	if !d.Remove("b") || d.Remove("b") {
		t.Fatal("bad Remove")
	}
	var zero Dictionary[int, string]
	zero.Set(1, "x")
	if v, ok := zero.TryGetValue(1); !ok || v != "x" {
		t.Fatal("zero value not usable")
	}
	d.Clear()
	if d.Count() != 0 {
		t.Fatal("Clear failed")
	}
}
