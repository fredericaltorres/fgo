// Package SystemPath is a Go re-implementation of the C# System.IO.Path class.
//
// Behavior follows .NET (Core / 5+) on the current OS: on Windows both '\' and
// '/' are separators and drive letters / UNC / device paths are understood; on
// other systems only '/' is a separator.
//
// Differences forced by Go (there is no null string):
//   - Functions that return null in C# (GetDirectoryName, GetPathRoot) return "".
//   - ChangeExtension treats ext == "" like a C# null (remove the extension).
//   - Functions that throw in C# return an error.
//   - TryJoin / ReadOnlySpan overloads are not needed: Join and Combine are variadic.
//
// Usage:
//
//	import "hello/SystemPath"
//	p := SystemPath.Combine("a", "b", "c.txt")
package DynamicSugar

// List returns a new slice containing the given values, in order.
// It mirrors C# DS.List<T>(params T[] values) => values.ToList().
//
// Like ToList(), the result is always a fresh copy: calling List(s...) with an
// existing slice does not alias s. With no arguments it returns an empty
// (non-nil) slice, as ToList() returns an empty list.
func List[T any](values ...T) []T {
	result := make([]T, len(values))
	copy(result, values)
	return result
}

