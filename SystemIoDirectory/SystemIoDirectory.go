// Package SystemIoDirectory is a Go re-implementation of the C# System.IO.Directory class.
//
// Differences forced by Go (no exceptions, no overloads):
//   - Functions that throw in C# return an error. Use errors.Is(err, fs.ErrNotExist),
//     fs.ErrExist, fs.ErrPermission, etc. to test the cause.
//   - No overloads: GetFiles, GetDirectories, GetFileSystemEntries and the Enumerate*
//     forms always take (path, searchPattern, searchOption). Use "*" and
//     SearchTopDirectoryOnly for the C# defaults.
//   - Enumerate* functions call a callback per result (return false to stop) instead of
//     returning a lazy IEnumerable.
//   - Results are the given path joined with the entry name (a relative path stays relative).
//   - Subdirectories are visited breadth-first; symlinks to directories are listed but
//     not recursed into.
//   - Search patterns support '*' and '?'; "*.*" matches everything. Matching is
//     case-insensitive on Windows and macOS.
//   - Delete removes an empty directory; DeleteAll is the recursive form (Delete(path, true)).
//   - Creation time is not portable in Go: Get/SetCreationTime fall back to the
//     last-write time / return errors.ErrUnsupported.
//   - Move does not copy across volumes. GetAccessControl/SetAccessControl are not provided.
//
// Usage:
//
//	import "hello/SystemIoDirectory"
//	files, err := SystemIoDirectory.GetFiles(".", "*.go", SystemIoDirectory.SearchAllDirectories)
package SystemIoDirectory

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// SearchOption mirrors System.IO.SearchOption.
type SearchOption int

const (
	// SearchTopDirectoryOnly searches only the given directory.
	SearchTopDirectoryOnly SearchOption = iota
	// SearchAllDirectories searches the directory and all subdirectories.
	SearchAllDirectories
)

var caseInsensitive = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

// ---------------------------------------------------------------------------
// Pattern matching and enumeration
// ---------------------------------------------------------------------------

// matchPattern matches name against a pattern with '*' and '?' wildcards.
func matchPattern(pattern, name string) bool {
	if pattern == "" || pattern == "*" || pattern == "*.*" {
		return true
	}
	if caseInsensitive {
		pattern, name = strings.ToLower(pattern), strings.ToLower(name)
	}
	p, n := []rune(pattern), []rune(name)
	pi, ni, star, mark := 0, 0, -1, 0
	for ni < len(n) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == n[ni]) && p[pi] != '*':
			pi++
			ni++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, ni
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			ni = mark
		default:
			return false
		}
	}
	for pi < len(p) && p[pi] == '*' {
		pi++
	}
	return pi == len(p)
}

type kind int

const (
	kFiles kind = 1 << iota
	kDirs
)

func isDir(path string, e fs.DirEntry) bool {
	if e.IsDir() {
		return true
	}
	if e.Type()&fs.ModeSymlink != 0 {
		if st, err := os.Stat(filepath.Join(path, e.Name())); err == nil {
			return st.IsDir()
		}
	}
	return false
}

func enumerate(path, pattern string, opt SearchOption, k kind, fn func(string) bool) error {
	if path == "" {
		return errors.New("path is empty")
	}
	if st, err := os.Stat(path); err != nil {
		return &fs.PathError{Op: "enumerate", Path: path, Err: err}
	} else if !st.IsDir() {
		return &fs.PathError{Op: "enumerate", Path: path, Err: errors.New("not a directory")}
	}
	queue := []string{path}
	for len(queue) > 0 {
		dir := queue[0]
		queue = queue[1:]
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		var sub []string
		for _, e := range entries {
			d := isDir(dir, e)
			full := filepath.Join(dir, e.Name())
			if matchPattern(pattern, e.Name()) && ((d && k&kDirs != 0) || (!d && k&kFiles != 0)) {
				if !fn(full) {
					return nil
				}
			}
			if d && opt == SearchAllDirectories && e.Type()&fs.ModeSymlink == 0 {
				sub = append(sub, full)
			}
		}
		queue = append(queue, sub...)
	}
	return nil
}

func collect(path, pattern string, opt SearchOption, k kind) ([]string, error) {
	res := []string{}
	err := enumerate(path, pattern, opt, k, func(s string) bool { res = append(res, s); return true })
	if err != nil {
		return nil, err
	}
	return res, nil
}

// EnumerateFiles calls fn for each file matching the pattern; fn returns false to stop.
func EnumerateFiles(path, searchPattern string, opt SearchOption, fn func(string) bool) error {
	return enumerate(path, searchPattern, opt, kFiles, fn)
}

// EnumerateDirectories calls fn for each directory matching the pattern.
func EnumerateDirectories(path, searchPattern string, opt SearchOption, fn func(string) bool) error {
	return enumerate(path, searchPattern, opt, kDirs, fn)
}

// EnumerateFileSystemEntries calls fn for each file or directory matching the pattern.
func EnumerateFileSystemEntries(path, searchPattern string, opt SearchOption, fn func(string) bool) error {
	return enumerate(path, searchPattern, opt, kFiles|kDirs, fn)
}

// GetFiles returns the files matching the pattern.
func GetFiles(path, searchPattern string, opt SearchOption) ([]string, error) {
	return collect(path, searchPattern, opt, kFiles)
}

// GetDirectories returns the directories matching the pattern.
func GetDirectories(path, searchPattern string, opt SearchOption) ([]string, error) {
	return collect(path, searchPattern, opt, kDirs)
}

// GetFileSystemEntries returns the files and directories matching the pattern.
func GetFileSystemEntries(path, searchPattern string, opt SearchOption) ([]string, error) {
	return collect(path, searchPattern, opt, kFiles|kDirs)
}

// ---------------------------------------------------------------------------
// Create / delete / move / exists
// ---------------------------------------------------------------------------

// CreateDirectory creates path and any missing parents. It succeeds if it already exists.
func CreateDirectory(path string) error {
	if path == "" {
		return errors.New("path is empty")
	}
	if st, err := os.Stat(path); err == nil && !st.IsDir() {
		return &fs.PathError{Op: "mkdir", Path: path, Err: fs.ErrExist}
	}
	return os.MkdirAll(path, 0o777)
}

// CreateTempSubdirectory creates a uniquely named directory in the temp folder.
// prefix may be empty.
func CreateTempSubdirectory(prefix string) (string, error) {
	return os.MkdirTemp("", prefix)
}

// CreateSymbolicLink creates path as a symbolic link pointing to pathToTarget.
func CreateSymbolicLink(path, pathToTarget string) error {
	return os.Symlink(pathToTarget, path)
}

// ResolveLinkTarget returns the target of the symbolic link at linkPath.
// If returnFinalTarget is true, all links in the chain are followed.
func ResolveLinkTarget(linkPath string, returnFinalTarget bool) (string, error) {
	if returnFinalTarget {
		return filepath.EvalSymlinks(linkPath)
	}
	return os.Readlink(linkPath)
}

// Delete removes an empty directory (C# Directory.Delete(path)).
func Delete(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return &fs.PathError{Op: "rmdir", Path: path, Err: errors.New("not a directory")}
	}
	return os.Remove(path)
}

// DeleteAll removes a directory and its contents (C# Directory.Delete(path, true)).
// Unlike os.RemoveAll it fails if path does not exist, as in C#.
func DeleteAll(path string) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return &fs.PathError{Op: "rmdir", Path: path, Err: errors.New("not a directory")}
	}
	return os.RemoveAll(path)
}

// Exists reports whether path refers to an existing directory.
// Like C#, it returns false instead of failing on errors or an empty path.
func Exists(path string) bool {
	if path == "" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && st.IsDir()
}

// Move renames/moves a directory. The destination must not exist.
func Move(sourceDirName, destDirName string) error {
	if sourceDirName == "" || destDirName == "" {
		return errors.New("path is empty")
	}
	st, err := os.Stat(sourceDirName)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return &fs.PathError{Op: "move", Path: sourceDirName, Err: errors.New("not a directory")}
	}
	if _, err := os.Lstat(destDirName); err == nil {
		return &fs.PathError{Op: "move", Path: destDirName, Err: fs.ErrExist}
	}
	return os.Rename(sourceDirName, destDirName)
}

// ---------------------------------------------------------------------------
// Current directory and path information
// ---------------------------------------------------------------------------

// GetCurrentDirectory returns the current working directory.
func GetCurrentDirectory() (string, error) { return os.Getwd() }

// SetCurrentDirectory changes the current working directory.
func SetCurrentDirectory(path string) error {
	if path == "" {
		return errors.New("path is empty")
	}
	return os.Chdir(path)
}

// GetDirectoryRoot returns the root of the (full) path, e.g. "C:\" or "/".
func GetDirectoryRoot(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	vol := filepath.VolumeName(abs)
	return vol + string(filepath.Separator), nil
}

// GetParent returns the parent directory of path, or "" if path is a root.
func GetParent(path string) (string, error) {
	if path == "" {
		return "", errors.New("path is empty")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	abs = filepath.Clean(abs)
	parent := filepath.Dir(abs)
	if parent == abs {
		return "", nil
	}
	return parent, nil
}

// GetLogicalDrives returns the drive roots ("C:\", ...) on Windows, or ["/"] elsewhere.
func GetLogicalDrives() []string {
	if runtime.GOOS != "windows" {
		return []string{"/"}
	}
	var drives []string
	for c := 'A'; c <= 'Z'; c++ {
		root := string(c) + `:\`
		if _, err := os.Stat(root); err == nil {
			drives = append(drives, root)
		}
	}
	return drives
}

// ---------------------------------------------------------------------------
// Timestamps
// ---------------------------------------------------------------------------

func modTime(path string) (time.Time, error) {
	st, err := os.Stat(path)
	if err != nil {
		return time.Time{}, err
	}
	return st.ModTime(), nil
}

// GetCreationTime returns the creation time in local time. Go has no portable way to read
// it, so the last-write time is returned.
func GetCreationTime(path string) (time.Time, error) {
	t, err := modTime(path)
	return t.Local(), err
}

// GetCreationTimeUtc is GetCreationTime in UTC.
func GetCreationTimeUtc(path string) (time.Time, error) {
	t, err := modTime(path)
	return t.UTC(), err
}

// GetLastWriteTime returns the last write time in local time.
func GetLastWriteTime(path string) (time.Time, error) {
	t, err := modTime(path)
	return t.Local(), err
}

// GetLastWriteTimeUtc returns the last write time in UTC.
func GetLastWriteTimeUtc(path string) (time.Time, error) {
	t, err := modTime(path)
	return t.UTC(), err
}

// GetLastAccessTime returns the last access time in local time. Go has no portable way to
// read it, so the last-write time is returned.
func GetLastAccessTime(path string) (time.Time, error) { return GetLastWriteTime(path) }

// GetLastAccessTimeUtc is GetLastAccessTime in UTC.
func GetLastAccessTimeUtc(path string) (time.Time, error) { return GetLastWriteTimeUtc(path) }

// SetCreationTime is not supported portably and returns errors.ErrUnsupported.
func SetCreationTime(path string, t time.Time) error { return errors.ErrUnsupported }

// SetCreationTimeUtc is not supported portably and returns errors.ErrUnsupported.
func SetCreationTimeUtc(path string, t time.Time) error { return errors.ErrUnsupported }

// SetLastWriteTime sets the modification time (the access time is left as the same value).
func SetLastWriteTime(path string, t time.Time) error { return os.Chtimes(path, t, t) }

// SetLastWriteTimeUtc is SetLastWriteTime for a UTC value.
func SetLastWriteTimeUtc(path string, t time.Time) error { return os.Chtimes(path, t, t) }

// SetLastAccessTime sets the access time, preserving the modification time.
func SetLastAccessTime(path string, t time.Time) error {
	m, err := modTime(path)
	if err != nil {
		return err
	}
	return os.Chtimes(path, t, m)
}

// SetLastAccessTimeUtc is SetLastAccessTime for a UTC value.
func SetLastAccessTimeUtc(path string, t time.Time) error { return SetLastAccessTime(path, t) }
