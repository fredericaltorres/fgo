package list

import (
	"fmt"
	"slices"
)

// List is a minimal generic list, similar to List<T> in C#.
type List[T any] struct {
	items []T
}

func (l *List[T]) Add(item T) {
	l.items = append(l.items, item)
}

func (l *List[T]) Get(i int) T {
	return l.items[i]
}

func (l *List[T]) Count() int {
	return len(l.items)
}

// RemoveAt removes the item at index i, like List<T>.RemoveAt in C#.
// Go has no exceptions, so an out-of-range index returns an error.
func (l *List[T]) RemoveAt(i int) error {
	if i < 0 || i >= len(l.items) {
		return fmt.Errorf("index %d out of range [0, %d)", i, len(l.items))
	}
	l.items = slices.Delete(l.items, i, i+1)
	return nil
}

// Filter returns a new list with the items for which keep returns true,
// like list.Where(...).ToList() in C#. The original list is not modified.
func (l *List[T]) Filter(keep func(T) bool) *List[T] {
	result := &List[T]{}
	for _, item := range l.items {
		if keep(item) {
			result.Add(item)
		}
	}
	return result
}



