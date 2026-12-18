// Package SystemIoFile is a Go re-implementation of the C# System.IO.File class.
//
// Differences forced by Go (no exceptions, no null, no overloads):
//   - Functions that throw in C# return an error. Use errors.Is(err, fs.ErrNotExist),
//     fs.ErrExist, fs.ErrPermission, etc. to test the cause.
//   - Text is written as UTF-8 without BOM (the .NET default). ReadAllText and
//     ReadAllLines detect a UTF-8, UTF-16 or UTF-32 BOM; ReadLines and OpenText
//     handle UTF-8 only (a UTF-8 BOM is skipped).
//   - Async variants are not provided; call the sync function from a goroutine.
//   - ReadLines takes a callback instead of returning a lazy IEnumerable.
//   - The FileShare parameter of Open is not supported.
//   - Not supported without OS-specific code and returning errors.ErrUnsupported:
//     SetCreationTime(Utc), Encrypt, Decrypt, SetAttributes for anything other
//     than the ReadOnly bit, and Get/SetUnixFileMode on Windows.
//
// Usage:
//
//	import "hello/SystemIoFile"
//	err := SystemIoFile.WriteAllText("a.txt", "hello")
//	text, err := SystemIoFile.ReadAllText("a.txt")
package SystemIoFile

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

const perm = 0o666

var newline = func() string {
	if runtime.GOOS == "windows" {
		return "\r\n"
	}
	return "\n"
}()

// ---------------------------------------------------------------------------
// Enums used by Open / GetAttributes
// ---------------------------------------------------------------------------

// FileMode mirrors System.IO.FileMode.
type FileMode int

const (
	FileModeCreateNew FileMode = iota + 1
	FileModeCreate
	FileModeOpen
	FileModeOpenOrCreate
	FileModeTruncate
	FileModeAppend
)

// FileAccess mirrors System.IO.FileAccess.
type FileAccess int

const (
	FileAccessRead      FileAccess = 1
	FileAccessWrite     FileAccess = 2
	FileAccessReadWrite FileAccess = 3
)

// FileAttributes mirrors System.IO.FileAttributes (same numeric values).
type FileAttributes int

const (
	AttrReadOnly        FileAttributes = 0x1
	AttrHidden          FileAttributes = 0x2
	AttrSystem          FileAttributes = 0x4
	AttrDirectory       FileAttributes = 0x10
	AttrArchive         FileAttributes = 0x20
	AttrDevice          FileAttributes = 0x40
	AttrNormal          FileAttributes = 0x80
	AttrTemporary       FileAttributes = 0x100
	AttrSparseFile      FileAttributes = 0x200
	AttrReparsePoint    FileAttributes = 0x400
	AttrCompressed      FileAttributes = 0x800
	AttrOffline         FileAttributes = 0x1000
	AttrNotContentIndex FileAttributes = 0x2000
	AttrEncrypted       FileAttributes = 0x4000
	AttrIntegrityStream FileAttributes = 0x8000
	AttrNoScrubData     FileAttributes = 0x20000
)

// ---------------------------------------------------------------------------
// Text decoding / line splitting helpers
// ---------------------------------------------------------------------------

func decodeUTF32(b []byte, bigEndian bool) string {
	var sb strings.Builder
	for i := 0; i+4 <= len(b); i += 4 {
		var r uint32
		if bigEndian {
			r = uint32(b[i])<<24 | uint32(b[i+1])<<16 | uint32(b[i+2])<<8 | uint32(b[i+3])
		} else {
			r = uint32(b[i+3])<<24 | uint32(b[i+2])<<16 | uint32(b[i+1])<<8 | uint32(b[i])
		}
		if r > utf8.MaxRune || (r >= 0xD800 && r <= 0xDFFF) {
			r = utf8.RuneError
		}
		sb.WriteRune(rune(r))
	}
	return sb.String()
}

func decodeUTF16(b []byte, bigEndian bool) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+2 <= len(b); i += 2 {
		if bigEndian {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return string(utf16.Decode(u))
}

// decodeText decodes bytes using BOM detection, defaulting to UTF-8.
func decodeText(b []byte) string {
	switch {
	case len(b) >= 4 && b[0] == 0xFF && b[1] == 0xFE && b[2] == 0 && b[3] == 0:
		return decodeUTF32(b[4:], false)
	case len(b) >= 4 && b[0] == 0 && b[1] == 0 && b[2] == 0xFE && b[3] == 0xFF:
		return decodeUTF32(b[4:], true)
	case len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF:
		b = b[3:]
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		return decodeUTF16(b[2:], false)
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		return decodeUTF16(b[2:], true)
	}
	return strings.ToValidUTF8(string(b), "\uFFFD")
}

// splitLines splits on \r\n, \n and \r like StreamReader.ReadLine.
func splitLines(s string) []string {
	lines := []string{}
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' || s[i] == '\r' {
			lines = append(lines, s[start:i])
			if s[i] == '\r' && i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}

// ---------------------------------------------------------------------------
// StreamReader / StreamWriter (return types of OpenText, CreateText, AppendText)
// ---------------------------------------------------------------------------

// StreamReader reads UTF-8 text from a file (System.IO.StreamReader).
type StreamReader struct {
	r *bufio.Reader
	f *os.File
}

func newStreamReader(f *os.File) *StreamReader {
	r := bufio.NewReader(f)
	if head, err := r.Peek(3); err == nil && head[0] == 0xEF && head[1] == 0xBB && head[2] == 0xBF {
		_, _ = r.Discard(3)
	}
	return &StreamReader{r: r, f: f}
}

// Read implements io.Reader.
func (s *StreamReader) Read(p []byte) (int, error) { return s.r.Read(p) }

// EndOfStream reports whether no more data can be read.
func (s *StreamReader) EndOfStream() bool {
	_, err := s.r.Peek(1)
	return err != nil
}

// ReadLine returns the next line without its terminator. It returns io.EOF
// when there are no more lines.
func (s *StreamReader) ReadLine() (string, error) {
	var buf []byte
	for {
		c, err := s.r.ReadByte()
		if err != nil {
			if err == io.EOF && len(buf) > 0 {
				return string(buf), nil
			}
			return "", err
		}
		switch c {
		case '\n':
			return string(buf), nil
		case '\r':
			if n, err := s.r.Peek(1); err == nil && n[0] == '\n' {
				_, _ = s.r.Discard(1)
			}
			return string(buf), nil
		}
		buf = append(buf, c)
	}
}

// ReadToEnd reads the rest of the stream.
func (s *StreamReader) ReadToEnd() (string, error) {
	b, err := io.ReadAll(s.r)
	return strings.ToValidUTF8(string(b), "\uFFFD"), err
}

// Close closes the underlying file.
func (s *StreamReader) Close() error { return s.f.Close() }

// StreamWriter writes UTF-8 text to a file (System.IO.StreamWriter). Buffered:
// call Flush or Close.
type StreamWriter struct {
	*bufio.Writer
	f *os.File
}

// WriteLine writes s followed by the platform newline.
func (w *StreamWriter) WriteLine(s string) error {
	_, err := w.WriteString(s + newline)
	return err
}

// Close flushes and closes the underlying file.
func (w *StreamWriter) Close() error {
	ferr := w.Flush()
	cerr := w.f.Close()
	if ferr != nil {
		return ferr
	}
	return cerr
}

// ---------------------------------------------------------------------------
// Append*
// ---------------------------------------------------------------------------

func openAppend(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, perm)
}

func writeTo(f *os.File, s string) error {
	_, err := f.WriteString(s)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// AppendAllText appends text to the file, creating it if needed.
func AppendAllText(path, contents string) error {
	f, err := openAppend(path)
	if err != nil {
		return err
	}
	return writeTo(f, contents)
}

// AppendAllLines appends each line followed by a newline, creating the file if needed.
func AppendAllLines(path string, lines []string) error {
	return AppendAllText(path, joinLines(lines))
}

// AppendText opens (or creates) the file for appending text.
func AppendText(path string) (*StreamWriter, error) {
	f, err := openAppend(path)
	if err != nil {
		return nil, err
	}
	return &StreamWriter{Writer: bufio.NewWriter(f), f: f}, nil
}

func joinLines(lines []string) string {
	var sb strings.Builder
	for _, l := range lines {
		sb.WriteString(l)
		sb.WriteString(newline)
	}
	return sb.String()
}

// ---------------------------------------------------------------------------
// Copy / Move / Replace / Delete / Exists
// ---------------------------------------------------------------------------

// Copy copies src to dst. If dst exists and overwrite is false, it fails with
// an error satisfying errors.Is(err, fs.ErrExist). Permissions and the
// modification time are preserved.
func Copy(src, dst string, overwrite bool) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	si, err := in.Stat()
	if err != nil {
		return err
	}
	if si.IsDir() {
		return &os.PathError{Op: "copy", Path: src, Err: errors.New("source is a directory")}
	}
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if overwrite {
		if di, err := os.Stat(dst); err == nil {
			if os.SameFile(si, di) {
				return &os.PathError{Op: "copy", Path: dst, Err: errors.New("source and destination are the same file")}
			}
		}
		flags = os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	}
	out, err := os.OpenFile(dst, flags, si.Mode().Perm())
	if err != nil {
		return err
	}
	if _, err = io.Copy(out, in); err != nil {
		out.Close()
		if !overwrite {
			os.Remove(dst)
		}
		return err
	}
	if err = out.Close(); err != nil {
		return err
	}
	return os.Chtimes(dst, time.Now(), si.ModTime())
}

// Move renames src to dst (falling back to copy+delete across volumes). If dst
// exists and overwrite is false, it fails with fs.ErrExist.
func Move(src, dst string, overwrite bool) error {
	si, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if si.IsDir() {
		return &os.PathError{Op: "move", Path: src, Err: errors.New("source is a directory")}
	}
	if !overwrite {
		if _, err := os.Lstat(dst); err == nil {
			return &os.PathError{Op: "move", Path: dst, Err: os.ErrExist}
		}
	}
	rerr := os.Rename(src, dst)
	if rerr == nil {
		return nil
	}
	if cerr := Copy(src, dst, overwrite); cerr != nil {
		return rerr
	}
	return os.Remove(src)
}

// Replace replaces dest with source. If backup is not "", the old dest is kept
// there. Not atomic, unlike the Windows ReplaceFile API used by .NET.
func Replace(source, dest, backup string) error {
	if _, err := os.Stat(dest); err != nil {
		return err
	}
	if _, err := os.Stat(source); err != nil {
		return err
	}
	if backup != "" {
		if err := os.Remove(backup); err != nil && !os.IsNotExist(err) {
			return err
		}
		if err := os.Rename(dest, backup); err != nil {
			return err
		}
	}
	if err := os.Rename(source, dest); err != nil {
		if backup != "" {
			_ = os.Rename(backup, dest)
		}
		return err
	}
	return nil
}

// Delete removes the file. Like C#, it does nothing if the file does not exist;
// it fails if path is a directory.
func Delete(path string) error {
	fi, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if fi.IsDir() {
		return &os.PathError{Op: "delete", Path: path, Err: os.ErrPermission}
	}
	return os.Remove(path)
}

// Exists reports whether path is an existing file (false for directories).
func Exists(path string) bool {
	if path == "" {
		return false
	}
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

// ---------------------------------------------------------------------------
// Create / Open*
// ---------------------------------------------------------------------------

// Create creates or truncates the file and opens it for read/write.
func Create(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_TRUNC, perm)
}

// CreateText creates or truncates the file and returns a text writer.
func CreateText(path string) (*StreamWriter, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, perm)
	if err != nil {
		return nil, err
	}
	return &StreamWriter{Writer: bufio.NewWriter(f), f: f}, nil
}

// Open opens a file with the given mode and access (FileShare is not supported).
func Open(path string, mode FileMode, access FileAccess) (*os.File, error) {
	var flags int
	switch access {
	case FileAccessRead:
		flags = os.O_RDONLY
	case FileAccessWrite:
		flags = os.O_WRONLY
	case FileAccessReadWrite:
		flags = os.O_RDWR
	default:
		return nil, errors.New("SystemIoFile: invalid FileAccess")
	}
	if access == FileAccessRead && (mode == FileModeCreateNew || mode == FileModeCreate ||
		mode == FileModeTruncate || mode == FileModeAppend) {
		return nil, errors.New("SystemIoFile: FileMode requires write access")
	}
	switch mode {
	case FileModeCreateNew:
		flags |= os.O_CREATE | os.O_EXCL
	case FileModeCreate:
		flags |= os.O_CREATE | os.O_TRUNC
	case FileModeOpen:
	case FileModeOpenOrCreate:
		flags |= os.O_CREATE
	case FileModeTruncate:
		flags |= os.O_TRUNC
	case FileModeAppend:
		if access != FileAccessWrite {
			return nil, errors.New("SystemIoFile: FileMode.Append requires FileAccess.Write")
		}
		flags |= os.O_CREATE | os.O_APPEND
	default:
		return nil, errors.New("SystemIoFile: invalid FileMode")
	}
	return os.OpenFile(path, flags, perm)
}

// OpenHandle opens a file and returns the OS file handle (the *os.File; use Fd()
// for the raw handle). Equivalent to Open.
func OpenHandle(path string, mode FileMode, access FileAccess) (*os.File, error) {
	return Open(path, mode, access)
}

// OpenRead opens an existing file for reading.
func OpenRead(path string) (*os.File, error) { return os.Open(path) }

// OpenWrite opens or creates a file for writing, without truncating it.
func OpenWrite(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_WRONLY|os.O_CREATE, perm)
}

// OpenText opens an existing file for reading text (UTF-8; a BOM is skipped).
func OpenText(path string) (*StreamReader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	return newStreamReader(f), nil
}

// ---------------------------------------------------------------------------
// Read* / Write*
// ---------------------------------------------------------------------------

// ReadAllBytes reads the whole file.
func ReadAllBytes(path string) ([]byte, error) { return os.ReadFile(path) }

// ReadAllText reads the whole file as text, honouring a BOM, default UTF-8.
func ReadAllText(path string) (string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return decodeText(b), nil
}

// ReadAllLines reads the file as lines (\r\n, \n and \r all end a line).
func ReadAllLines(path string) ([]string, error) {
	s, err := ReadAllText(path)
	if err != nil {
		return nil, err
	}
	return splitLines(s), nil
}

// ReadLines streams the file line by line, calling fn for each. Return false
// from fn to stop early.
func ReadLines(path string, fn func(line string) bool) error {
	r, err := OpenText(path)
	if err != nil {
		return err
	}
	defer r.Close()
	for {
		line, err := r.ReadLine()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if !fn(line) {
			return nil
		}
	}
}

// WriteAllBytes creates or truncates the file and writes data.
func WriteAllBytes(path string, data []byte) error { return os.WriteFile(path, data, perm) }

// WriteAllText creates or truncates the file and writes text as UTF-8 (no BOM).
func WriteAllText(path, contents string) error {
	return os.WriteFile(path, []byte(contents), perm)
}

// WriteAllLines creates or truncates the file and writes each line followed by a newline.
func WriteAllLines(path string, lines []string) error {
	return WriteAllText(path, joinLines(lines))
}

// ---------------------------------------------------------------------------
// Attributes
// ---------------------------------------------------------------------------

// GetAttributes returns the attributes of the file or directory (of the link
// itself for a symlink). On Windows these are the native attributes; elsewhere
// they are derived (ReadOnly, Hidden for dot-files, Directory, ReparsePoint).
func GetAttributes(path string) (FileAttributes, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	if v := sysStruct(fi); v.IsValid() {
		if f := v.FieldByName("FileAttributes"); f.IsValid() {
			return FileAttributes(f.Uint()), nil
		}
	}
	var a FileAttributes
	if fi.IsDir() {
		a |= AttrDirectory
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		a |= AttrReparsePoint
	}
	if fi.Mode().Perm()&0o222 == 0 {
		a |= AttrReadOnly
	}
	if strings.HasPrefix(filepath.Base(path), ".") {
		a |= AttrHidden
	}
	if a == 0 {
		a = AttrNormal
	}
	return a, nil
}

// SetAttributes sets the file attributes. Only the ReadOnly bit can be changed;
// asking to change other bits (other than Normal/Archive) returns errors.ErrUnsupported.
func SetAttributes(path string, attrs FileAttributes) error {
	cur, err := GetAttributes(path)
	if err != nil {
		return err
	}
	if (cur^attrs)&^(AttrReadOnly|AttrNormal|AttrArchive) != 0 {
		return &os.PathError{Op: "setattributes", Path: path, Err: errors.ErrUnsupported}
	}
	fi, err := os.Stat(path)
	if err != nil {
		return err
	}
	mode := fi.Mode().Perm()
	if attrs&AttrReadOnly != 0 {
		mode &^= 0o222
	} else {
		mode |= 0o200
	}
	return os.Chmod(path, mode)
}

// ---------------------------------------------------------------------------
// Times
// ---------------------------------------------------------------------------

// sysStruct returns the dereferenced struct behind FileInfo.Sys(), or an
// invalid Value. Reflection keeps this file free of OS-specific build tags.
func sysStruct(fi os.FileInfo) reflect.Value {
	v := reflect.ValueOf(fi.Sys())
	if v.Kind() == reflect.Pointer {
		v = v.Elem()
	}
	if !v.IsValid() || v.Kind() != reflect.Struct {
		return reflect.Value{}
	}
	return v
}

func fileTimeToTime(v reflect.Value) (time.Time, bool) {
	lo, hi := v.FieldByName("LowDateTime"), v.FieldByName("HighDateTime")
	if !lo.IsValid() || !hi.IsValid() {
		return time.Time{}, false
	}
	ft := int64(hi.Uint())<<32 | int64(lo.Uint())
	return time.Unix(ft/10_000_000-11644473600, (ft%10_000_000)*100), true
}

func timespecToTime(v reflect.Value) (time.Time, bool) {
	sec, nsec := v.FieldByName("Sec"), v.FieldByName("Nsec")
	if !sec.IsValid() || !nsec.IsValid() {
		return time.Time{}, false
	}
	return time.Unix(sec.Int(), nsec.Int()), true
}

// timesOf extracts creation, access and write times from a FileInfo.
func timesOf(fi os.FileInfo) (created, accessed, written time.Time) {
	written = fi.ModTime()
	created, accessed = written, written
	v := sysStruct(fi)
	if !v.IsValid() {
		return
	}
	if ct := v.FieldByName("CreationTime"); ct.IsValid() { // Windows
		if t, ok := fileTimeToTime(ct); ok {
			created = t
		}
		if t, ok := fileTimeToTime(v.FieldByName("LastAccessTime")); ok {
			accessed = t
		}
		return
	}
	for _, name := range []string{"Atim", "Atimespec"} { // Unix
		if f := v.FieldByName(name); f.IsValid() {
			if t, ok := timespecToTime(f); ok {
				accessed = t
			}
		}
	}
	for _, name := range []string{"Ctim", "Ctimespec"} {
		if f := v.FieldByName(name); f.IsValid() {
			if t, ok := timespecToTime(f); ok && t.Before(written) {
				created = t // no portable birth time: use the earlier of ctime/mtime
			}
		}
	}
	return
}

var missingFileTime = time.Date(1601, 1, 1, 0, 0, 0, 0, time.UTC)

func fileTime(path string, pick func(c, a, w time.Time) time.Time) (time.Time, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return missingFileTime, nil // C# returns 1601-01-01 UTC for a missing file
		}
		return time.Time{}, err
	}
	c, a, w := timesOf(fi)
	return pick(c, a, w), nil
}

func pickCreated(c, _, _ time.Time) time.Time  { return c }
func pickAccessed(_, a, _ time.Time) time.Time { return a }
func pickWritten(_, _, w time.Time) time.Time  { return w }

// GetCreationTime returns the creation time in local time (1601-01-01 UTC if
// the file does not exist, as in C#).
func GetCreationTime(path string) (time.Time, error) {
	t, err := fileTime(path, pickCreated)
	return t.Local(), err
}

// GetCreationTimeUtc returns the creation time in UTC.
func GetCreationTimeUtc(path string) (time.Time, error) {
	t, err := fileTime(path, pickCreated)
	return t.UTC(), err
}

// GetLastAccessTime returns the last access time in local time.
func GetLastAccessTime(path string) (time.Time, error) {
	t, err := fileTime(path, pickAccessed)
	return t.Local(), err
}

// GetLastAccessTimeUtc returns the last access time in UTC.
func GetLastAccessTimeUtc(path string) (time.Time, error) {
	t, err := fileTime(path, pickAccessed)
	return t.UTC(), err
}

// GetLastWriteTime returns the last write time in local time.
func GetLastWriteTime(path string) (time.Time, error) {
	t, err := fileTime(path, pickWritten)
	return t.Local(), err
}

// GetLastWriteTimeUtc returns the last write time in UTC.
func GetLastWriteTimeUtc(path string) (time.Time, error) {
	t, err := fileTime(path, pickWritten)
	return t.UTC(), err
}

// SetCreationTime is not supported (needs OS-specific APIs).
func SetCreationTime(path string, t time.Time) error {
	return &os.PathError{Op: "setcreationtime", Path: path, Err: errors.ErrUnsupported}
}

// SetCreationTimeUtc is not supported (needs OS-specific APIs).
func SetCreationTimeUtc(path string, t time.Time) error { return SetCreationTime(path, t) }

// SetLastAccessTime sets the last access time, keeping the write time.
func SetLastAccessTime(path string, t time.Time) error {
	w, err := GetLastWriteTimeUtc(path)
	if err != nil {
		return err
	}
	return os.Chtimes(path, t, w)
}

// SetLastAccessTimeUtc is the same as SetLastAccessTime.
func SetLastAccessTimeUtc(path string, t time.Time) error { return SetLastAccessTime(path, t) }

// SetLastWriteTime sets the last write time, keeping the access time.
func SetLastWriteTime(path string, t time.Time) error {
	a, err := GetLastAccessTimeUtc(path)
	if err != nil {
		return err
	}
	return os.Chtimes(path, a, t)
}

// SetLastWriteTimeUtc is the same as SetLastWriteTime.
func SetLastWriteTimeUtc(path string, t time.Time) error { return SetLastWriteTime(path, t) }

// ---------------------------------------------------------------------------
// Unix file mode, links, encryption
// ---------------------------------------------------------------------------

// GetUnixFileMode returns the permission bits (plus setuid/setgid/sticky).
// Not supported on Windows.
func GetUnixFileMode(path string) (os.FileMode, error) {
	if runtime.GOOS == "windows" {
		return 0, &os.PathError{Op: "getunixfilemode", Path: path, Err: errors.ErrUnsupported}
	}
	fi, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return fi.Mode() & (os.ModePerm | os.ModeSetuid | os.ModeSetgid | os.ModeSticky), nil
}

// SetUnixFileMode sets the permission bits. Not supported on Windows.
func SetUnixFileMode(path string, mode os.FileMode) error {
	if runtime.GOOS == "windows" {
		return &os.PathError{Op: "setunixfilemode", Path: path, Err: errors.ErrUnsupported}
	}
	return os.Chmod(path, mode&(os.ModePerm|os.ModeSetuid|os.ModeSetgid|os.ModeSticky))
}

// CreateSymbolicLink creates a symbolic link at path pointing to pathToTarget
// and returns the link's FileInfo.
func CreateSymbolicLink(path, pathToTarget string) (os.FileInfo, error) {
	if err := os.Symlink(pathToTarget, path); err != nil {
		return nil, err
	}
	return os.Lstat(path)
}

// ResolveLinkTarget returns the target of a symbolic link, or "" (and no
// error) if path is not a link. With returnFinalTarget it follows the whole
// chain to an absolute path.
func ResolveLinkTarget(linkPath string, returnFinalTarget bool) (string, error) {
	fi, err := os.Lstat(linkPath)
	if err != nil {
		return "", err
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		return "", nil
	}
	if returnFinalTarget {
		return filepath.EvalSymlinks(linkPath)
	}
	return os.Readlink(linkPath)
}

// Encrypt (NTFS EFS) is not supported.
func Encrypt(path string) error {
	return &os.PathError{Op: "encrypt", Path: path, Err: errors.ErrUnsupported}
}

// Decrypt (NTFS EFS) is not supported.
func Decrypt(path string) error {
	return &os.PathError{Op: "decrypt", Path: path, Err: errors.ErrUnsupported}
}
