package dictionary

import (
	"fmt"
)

// Dictionary is a minimal generic dictionary, similar to Dictionary<K,V> in C#.
// The zero value is ready to use. Enumeration order is not guaranteed
// (it follows Go map semantics).
type Dictionary[K comparable, V any] struct {
	items map[K]V
}

// New creates an empty dictionary.
func New[K comparable, V any]() *Dictionary[K, V] {
	return &Dictionary[K, V]{items: make(map[K]V)}
}

// Add adds a key/value pair, like Dictionary.Add in C#.
// Go has no exceptions, so a duplicate key returns an error.
func (d *Dictionary[K, V]) Add(key K, value V) error {
	if _, ok := d.items[key]; ok {
		return fmt.Errorf("key %v already exists", key)
	}
	d.Set(key, value)
	return nil
}

// Set adds or overwrites a value, like dict[key] = value in C#.
func (d *Dictionary[K, V]) Set(key K, value V) {
	if d.items == nil {
		d.items = make(map[K]V)
	}
	d.items[key] = value
}

// Get returns the value for key, like dict[key] in C#.
// A missing key returns an error (C# throws KeyNotFoundException).
func (d *Dictionary[K, V]) Get(key K) (V, error) {
	v, ok := d.items[key]
	if !ok {
		return v, fmt.Errorf("key %v not found", key)
	}
	return v, nil
}

// TryGetValue is like Dictionary.TryGetValue in C#.
func (d *Dictionary[K, V]) TryGetValue(key K) (V, bool) {
	v, ok := d.items[key]
	return v, ok
}

// ContainsKey reports whether key exists.
func (d *Dictionary[K, V]) ContainsKey(key K) bool {
	_, ok := d.items[key]
	return ok
}

// Remove deletes key and reports whether it was present.
func (d *Dictionary[K, V]) Remove(key K) bool {
	_, ok := d.items[key]
	delete(d.items, key)
	return ok
}

// Count returns the number of entries.
func (d *Dictionary[K, V]) Count() int {
	return len(d.items)
}

// Clear removes all entries.
func (d *Dictionary[K, V]) Clear() {
	clear(d.items)
}

// Keys returns a snapshot of the keys.
func (d *Dictionary[K, V]) Keys() []K {
	keys := make([]K, 0, len(d.items))
	for k := range d.items {
		keys = append(keys, k)
	}
	return keys
}

// Values returns a snapshot of the values.
func (d *Dictionary[K, V]) Values() []V {
	values := make([]V, 0, len(d.items))
	for _, v := range d.items {
		values = append(values, v)
	}
	return values
}

// ForEach calls fn for each entry, like foreach over KeyValuePair in C#.
// Iteration stops early if fn returns false.
func (d *Dictionary[K, V]) ForEach(fn func(key K, value V) bool) {
	for k, v := range d.items {
		if !fn(k, v) {
			return
		}
	}
}
