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
package SystemPath

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

var isWindows = runtime.GOOS == "windows"

// Platform constants (Path.DirectorySeparatorChar, etc.).
var (
	// DirectorySeparatorChar is '\' on Windows and '/' elsewhere.
	DirectorySeparatorChar rune = pick('\\', '/')
	// AltDirectorySeparatorChar is '/' on every platform.
	AltDirectorySeparatorChar rune = '/'
	// PathSeparator separates paths in an environment variable: ';' on Windows, ':' elsewhere.
	PathSeparator rune = pick(';', ':')
	// VolumeSeparatorChar is ':' on Windows and '/' elsewhere (as in .NET).
	VolumeSeparatorChar rune = pick(':', '/')
)

func pick(win, other rune) rune {
	if isWindows {
		return win
	}
	return other
}

func dirSep() byte { return byte(DirectorySeparatorChar) }

func isSep(c byte) bool {
	return c == '/' || (isWindows && c == '\\')
}

func isLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isDevicePath reports whether p starts with \\?\ or \\.\ (Windows only).
func isDevicePath(p string) bool {
	return isWindows && len(p) >= 4 && isSep(p[0]) && isSep(p[1]) &&
		(p[2] == '.' || p[2] == '?') && isSep(p[3])
}

// scan advances from i until the n-th separator (exclusive) or the end of p.
func scan(p string, i, n int) int {
	for i < len(p) {
		if isSep(p[i]) {
			n--
			if n == 0 {
				break
			}
		}
		i++
	}
	return i
}

// rootLength returns the length of the root portion of p (0 when relative).
func rootLength(p string) int {
	n := len(p)
	if !isWindows {
		if n > 0 && p[0] == '/' {
			return 1
		}
		return 0
	}
	switch {
	case isDevicePath(p):
		if n >= 8 && strings.EqualFold(p[4:7], "UNC") && isSep(p[7]) {
			return scan(p, 8, 2)
		}
		if n >= 6 && p[5] == ':' {
			if n >= 7 && isSep(p[6]) {
				return 7
			}
			return 6
		}
		j := scan(p, 4, 1)
		if j < n {
			j++
		}
		return j
	case n >= 2 && isSep(p[0]) && isSep(p[1]):
		return scan(p, 2, 2) // \\server\share
	case n >= 1 && isSep(p[0]):
		return 1
	case n >= 2 && isLetter(p[0]) && p[1] == ':':
		if n >= 3 && isSep(p[2]) {
			return 3
		}
		return 2
	}
	return 0
}

// normalizeSeparators converts '/' to '\' and collapses duplicate separators
// (Windows only; a leading UNC "\\" pair is preserved).
func normalizeSeparators(p string) string {
	if !isWindows || isDevicePath(p) {
		return p
	}
	b := make([]byte, 0, len(p))
	i := 0
	if len(p) >= 2 && isSep(p[0]) && isSep(p[1]) {
		b = append(b, '\\', '\\')
		i = 2
	}
	for ; i < len(p); i++ {
		c := p[i]
		if isSep(c) {
			if len(b) > 0 && b[len(b)-1] == '\\' {
				continue
			}
			c = '\\'
		}
		b = append(b, c)
	}
	return string(b)
}

// ---------------------------------------------------------------------------
// Path.ChangeExtension
// ---------------------------------------------------------------------------

// ChangeExtension changes the extension of path. An empty ext removes the
// extension (C# null). A leading '.' on ext is optional.
func ChangeExtension(path, ext string) string {
	if path == "" {
		return path
	}
	s := path
	for i := len(path) - 1; i >= 0; i-- {
		c := path[i]
		if c == '.' {
			s = path[:i]
			break
		}
		if isSep(c) {
			break
		}
	}
	if ext == "" {
		return s
	}
	if ext[0] != '.' {
		return s + "." + ext
	}
	return s + ext
}

// ---------------------------------------------------------------------------
// Path.Combine / Path.Join
// ---------------------------------------------------------------------------

// Combine concatenates paths. A later rooted path discards the earlier ones.
// No normalization is performed.
func Combine(paths ...string) string {
	result := ""
	for _, p := range paths {
		if p == "" {
			continue
		}
		if result == "" || IsPathRooted(p) {
			result = p
			continue
		}
		last := result[len(result)-1]
		if !isSep(last) && rune(last) != VolumeSeparatorChar {
			result += string(DirectorySeparatorChar)
		}
		result += p
	}
	return result
}

// Join concatenates paths with a separator, never discarding earlier parts
// (unlike Combine). No normalization is performed.
func Join(paths ...string) string {
	result := ""
	for _, p := range paths {
		if p == "" {
			continue
		}
		if result == "" {
			result = p
			continue
		}
		if isSep(result[len(result)-1]) || isSep(p[0]) {
			result += p
		} else {
			result += string(DirectorySeparatorChar) + p
		}
	}
	return result
}

// ---------------------------------------------------------------------------
// Path.EndsInDirectorySeparator / TrimEndingDirectorySeparator
// ---------------------------------------------------------------------------

// EndsInDirectorySeparator reports whether path ends in a separator.
func EndsInDirectorySeparator(path string) bool {
	return len(path) > 0 && isSep(path[len(path)-1])
}

// TrimEndingDirectorySeparator removes one trailing separator unless path is a root.
func TrimEndingDirectorySeparator(path string) string {
	if EndsInDirectorySeparator(path) && len(path) != rootLength(path) {
		return path[:len(path)-1]
	}
	return path
}

// ---------------------------------------------------------------------------
// Path.Exists
// ---------------------------------------------------------------------------

// Exists reports whether path refers to an existing file or directory.
func Exists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// ---------------------------------------------------------------------------
// Path.GetDirectoryName / GetExtension / GetFileName / GetFileNameWithoutExtension
// ---------------------------------------------------------------------------

// GetDirectoryName returns the directory portion of path. It returns "" for
// a root, an empty path, or a bare file name (C# returns null for the first two).
func GetDirectoryName(path string) string {
	root := rootLength(path)
	i := len(path)
	if i <= root {
		return ""
	}
	for i > root && !isSep(path[i-1]) {
		i--
	}
	for i > root && isSep(path[i-1]) {
		i--
	}
	return normalizeSeparators(path[:i])
}

// GetExtension returns the extension including the leading '.', or "".
func GetExtension(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		c := path[i]
		if c == '.' {
			if i != len(path)-1 {
				return path[i:]
			}
			return ""
		}
		if isSep(c) {
			break
		}
	}
	return ""
}

// GetFileName returns the file name and extension (everything after the last separator).
func GetFileName(path string) string {
	for i := len(path) - 1; i >= 0; i-- {
		if isSep(path[i]) || rune(path[i]) == VolumeSeparatorChar {
			return path[i+1:]
		}
	}
	return path
}

// GetFileNameWithoutExtension returns the file name without its last extension.
func GetFileNameWithoutExtension(path string) string {
	name := GetFileName(path)
	if i := strings.LastIndexByte(name, '.'); i >= 0 {
		return name[:i]
	}
	return name
}

// ---------------------------------------------------------------------------
// Path.GetFullPath / GetRelativePath
// ---------------------------------------------------------------------------

// GetFullPath returns the absolute path, resolving "." and ".." against the
// current directory. A trailing separator is preserved.
func GetFullPath(path string) (string, error) {
	if path == "" {
		return "", errors.New("SystemPath: path is empty")
	}
	if strings.IndexByte(path, 0) >= 0 {
		return "", errors.New("SystemPath: path contains a null character")
	}
	full, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if EndsInDirectorySeparator(path) && !EndsInDirectorySeparator(full) {
		full += string(DirectorySeparatorChar)
	}
	return full, nil
}

// GetFullPathRelativeTo resolves path against basePath, which must be fully
// qualified (the C# GetFullPath(path, basePath) overload).
func GetFullPathRelativeTo(path, basePath string) (string, error) {
	if path == "" {
		return "", errors.New("SystemPath: path is empty")
	}
	if basePath == "" || !IsPathFullyQualified(basePath) {
		return "", errors.New("SystemPath: basePath must be fully qualified")
	}
	if IsPathFullyQualified(path) {
		return GetFullPath(path)
	}
	if isWindows && isSep(path[0]) {
		// "\foo": rooted on the base path's volume.
		root := strings.TrimRight(GetPathRoot(basePath), `\/`)
		return GetFullPath(root + path)
	}
	return GetFullPath(Combine(basePath, path))
}

// GetRelativePath returns the path of `path` relative to `relativeTo`. If the
// two have different roots, the full path of `path` is returned.
func GetRelativePath(relativeTo, path string) (string, error) {
	if relativeTo == "" {
		return "", errors.New("SystemPath: relativeTo is empty")
	}
	if path == "" {
		return "", errors.New("SystemPath: path is empty")
	}
	from, err := GetFullPath(relativeTo)
	if err != nil {
		return "", err
	}
	to, err := GetFullPath(path)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(from, to)
	if err != nil {
		return to, nil // different roots
	}
	if rel != "." && EndsInDirectorySeparator(to) && !EndsInDirectorySeparator(rel) {
		rel += string(DirectorySeparatorChar)
	}
	return rel, nil
}

// ---------------------------------------------------------------------------
// Path.GetInvalidFileNameChars / GetInvalidPathChars
// ---------------------------------------------------------------------------

// GetInvalidFileNameChars returns the characters not allowed in a file name.
func GetInvalidFileNameChars() []rune {
	if !isWindows {
		return []rune{0, '/'}
	}
	chars := []rune{'"', '<', '>', '|', 0}
	for c := rune(1); c <= 31; c++ {
		chars = append(chars, c)
	}
	return append(chars, ':', '*', '?', '\\', '/')
}

// GetInvalidPathChars returns the characters not allowed in a path.
func GetInvalidPathChars() []rune {
	if !isWindows {
		return []rune{0}
	}
	chars := []rune{'|', 0}
	for c := rune(1); c <= 31; c++ {
		chars = append(chars, c)
	}
	return chars
}

// ---------------------------------------------------------------------------
// Path.GetPathRoot / IsPathRooted / IsPathFullyQualified / HasExtension
// ---------------------------------------------------------------------------

// GetPathRoot returns the root of path ("C:\", "\\server\share", "/"), or ""
// when path is empty or relative.
func GetPathRoot(path string) string {
	if path == "" {
		return ""
	}
	n := rootLength(path)
	if n == 0 {
		return ""
	}
	return normalizeSeparators(path[:n])
}

// IsPathRooted reports whether path starts with a root (absolute, or on
// Windows also "\foo" and "C:foo").
func IsPathRooted(path string) bool {
	if !isWindows {
		return len(path) > 0 && path[0] == '/'
	}
	return (len(path) >= 1 && isSep(path[0])) ||
		(len(path) >= 2 && isLetter(path[0]) && path[1] == ':')
}

// IsPathFullyQualified reports whether path is absolute and independent of
// the current directory or drive ("C:\x" yes; "\x" and "C:x" no on Windows).
func IsPathFullyQualified(path string) bool {
	if !isWindows {
		return IsPathRooted(path)
	}
	if len(path) < 2 {
		return false
	}
	if isSep(path[0]) {
		return path[1] == '?' || isSep(path[1])
	}
	return len(path) >= 3 && path[1] == ':' && isSep(path[2]) && isLetter(path[0])
}

// HasExtension reports whether path has a non-empty extension.
func HasExtension(path string) bool {
	return GetExtension(path) != ""
}

// ---------------------------------------------------------------------------
// Path.GetRandomFileName / GetTempFileName / GetTempPath / GetTempPath2
// ---------------------------------------------------------------------------

// GetRandomFileName returns a cryptographically random 8.3 file name
// (e.g. "k3xq0b7e.t2m"). Nothing is created on disk.
func GetRandomFileName() string {
	const alphabet = "abcdefghijklmnopqrstuvwxyz012345"
	var raw [11]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic(err)
	}
	out := make([]byte, 0, 12)
	for i, b := range raw {
		if i == 8 {
			out = append(out, '.')
		}
		out = append(out, alphabet[b&31])
	}
	return string(out)
}

// GetTempFileName creates a uniquely named zero-byte ".tmp" file in the temp
// directory and returns its full path.
func GetTempFileName() (string, error) {
	f, err := os.CreateTemp("", "tmp*.tmp")
	if err != nil {
		return "", err
	}
	name := f.Name()
	if err := f.Close(); err != nil {
		return "", err
	}
	return name, nil
}

// GetTempPath returns the system temp directory, with a trailing separator.
func GetTempPath() string {
	t := os.TempDir()
	if !EndsInDirectorySeparator(t) {
		t += string(DirectorySeparatorChar)
	}
	return t
}

// GetTempPath2 is equivalent to GetTempPath here (.NET 9 uses a per-user
// temp directory for privileged callers on Windows; Go has no such notion).
func GetTempPath2() string {
	return GetTempPath()
}
