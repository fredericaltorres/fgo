// jsonParser validates the syntax of a JSON file without using encoding/json.
//
// The work is split in three layers:
//
//	scanner (tokenizer): reads the file one character (rune) at a time and
//	                     tracks the line and column of each character.
//	lexer:               groups characters into JSON tokens ({ } [ ] : ,
//	                     strings, numbers, true, false, null).
//	parser:              checks that the token stream follows the JSON grammar
//	                     (RFC 8259) using recursive descent.
//
// Any syntax error is reported with its line number and column position.
package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"time"
	"unicode/utf8"
	"fgo/trace"
)

func main() {
	start := time.Now()
	exitCode := run()
	exitCode = run()
	exitCode = run()
	exitCode = run()
	exitCode = run()
	fmt.Printf("Duration: %v\n", time.Since(start))
	os.Exit(exitCode)
}

// run does the work and returns the process exit code: 0 for valid JSON,
// 1 for a syntax error, 2 for a usage or file error.
func run() int {
	if len(os.Args) != 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <file.json>\n", os.Args[0])
		return 2
	}
	fileName := os.Args[1]

	data, err := os.ReadFile(fileName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "Error: cannot read file %q: %v\n", fileName, err)
		return 2
	}

	// Ignore a UTF-8 byte order mark, which many Windows editors add.
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})

	p := newParser(data)
	if err := p.parse(); err != nil {
		fmt.Fprintf(os.Stderr, "%s: %s\n", fileName, err.format(data))
		return 1
	}

	trace.Log(fmt.Sprintf("%s: valid JSON (%d tokens, %d values)", fileName, p.tokenCount, p.valueCount))
	return 0
}

// ---------------------------------------------------------------------------
// Errors
// ---------------------------------------------------------------------------

// SyntaxError describes a JSON syntax error and where it happened.
type SyntaxError struct {
	Msg    string
	Line   int // 1-based line number
	Col    int // 1-based column, counted in characters (not bytes)
	Offset int // byte offset of the error in the input
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("syntax error at line %d, column %d: %s", e.Line, e.Col, e.Msg)
}

// format returns the error message followed by the offending line and a
// caret under the error column.
func (e *SyntaxError) format(data []byte) string {
	lineStart := bytes.LastIndexByte(data[:e.Offset], '\n') + 1
	lineEnd := bytes.IndexByte(data[lineStart:], '\n')
	if lineEnd < 0 {
		lineEnd = len(data) - lineStart
	}
	lineText := strings.TrimRight(string(data[lineStart:lineStart+lineEnd]), "\r")
	// Tabs would misalign the caret, so show them as single spaces.
	lineText = strings.ReplaceAll(lineText, "\t", " ")
	return fmt.Sprintf("%s\n%s\n%s^", e.Error(), lineText, strings.Repeat(" ", e.Col-1))
}

// Position is a location in the input.
type Position struct {
	Offset int // byte offset
	Line   int // 1-based
	Col    int // 1-based, in characters
}

func errorAt(pos Position, format string, args ...interface{}) *SyntaxError {
	return &SyntaxError{
		Msg:    fmt.Sprintf(format, args...),
		Line:   pos.Line,
		Col:    pos.Col,
		Offset: pos.Offset,
	}
}

// ---------------------------------------------------------------------------
// Scanner (tokenizer): characters with line/column tracking
// ---------------------------------------------------------------------------

const eof rune = -1

type scanner struct {
	data []byte
	pos  Position
}

func newScanner(data []byte) *scanner {
	return &scanner{data: data, pos: Position{Offset: 0, Line: 1, Col: 1}}
}

// peek returns the current character without consuming it, or eof.
// It reports an error if the input is not valid UTF-8.
func (s *scanner) peek() (rune, *SyntaxError) {
	if s.pos.Offset >= len(s.data) {
		return eof, nil
	}
	b := s.data[s.pos.Offset]
	if b < utf8.RuneSelf {
		return rune(b), nil
	}
	r, size := utf8.DecodeRune(s.data[s.pos.Offset:])
	if r == utf8.RuneError && size == 1 {
		return 0, errorAt(s.pos, "invalid UTF-8 byte 0x%02X", b)
	}
	return r, nil
}

// advance consumes the current character and updates the line and column.
func (s *scanner) advance() {
	if s.pos.Offset >= len(s.data) {
		return
	}
	b := s.data[s.pos.Offset]
	if b < utf8.RuneSelf {
		s.pos.Offset++
	} else {
		_, size := utf8.DecodeRune(s.data[s.pos.Offset:])
		s.pos.Offset += size
	}
	if b == '\n' {
		s.pos.Line++
		s.pos.Col = 1
	} else {
		s.pos.Col++
	}
}

// ---------------------------------------------------------------------------
// Lexer: characters -> tokens
// ---------------------------------------------------------------------------

type TokenKind int

const (
	TokEOF TokenKind = iota
	TokLeftBrace
	TokRightBrace
	TokLeftBracket
	TokRightBracket
	TokColon
	TokComma
	TokString
	TokNumber
	TokTrue
	TokFalse
	TokNull
)

func (k TokenKind) String() string {
	switch k {
	case TokEOF:
		return "end of input"
	case TokLeftBrace:
		return "'{'"
	case TokRightBrace:
		return "'}'"
	case TokLeftBracket:
		return "'['"
	case TokRightBracket:
		return "']'"
	case TokColon:
		return "':'"
	case TokComma:
		return "','"
	case TokString:
		return "string"
	case TokNumber:
		return "number"
	case TokTrue:
		return "'true'"
	case TokFalse:
		return "'false'"
	case TokNull:
		return "'null'"
	}
	return "unknown token"
}

type Token struct {
	Kind TokenKind
	Text string // raw text of the token as it appears in the input
	Pos  Position
}

type lexer struct {
	sc *scanner
}

func newLexer(data []byte) *lexer {
	return &lexer{sc: newScanner(data)}
}

func isDigit(r rune) bool { return r >= '0' && r <= '9' }

func isHexDigit(r rune) bool {
	return isDigit(r) || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F')
}

func isLetter(r rune) bool { return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') }

// describe returns a printable description of a character for error messages.
func describe(r rune) string {
	switch {
	case r == eof:
		return "end of input"
	case r == '\n':
		return "newline"
	case r == '\r':
		return "carriage return"
	case r == '\t':
		return "tab"
	case r < 0x20:
		return fmt.Sprintf("control character U+%04X", r)
	}
	return fmt.Sprintf("'%c'", r)
}

// skipWhitespace skips the four whitespace characters JSON allows.
func (this *lexer) skipWhitespace() *SyntaxError {
	for {
		r, err := this.sc.peek()
		if err != nil {
			return err
		}
		if r != ' ' && r != '\t' && r != '\n' && r != '\r' {
			return nil
		}
		this.sc.advance()
	}
}

// next returns the next token from the input.
func (this *lexer) next() (Token, *SyntaxError) {
	if err := this.skipWhitespace(); err != nil {
		return Token{}, err
	}
	start := this.sc.pos
	r, err := this.sc.peek()
	if err != nil {
		return Token{}, err
	}

	single := func(kind TokenKind) (Token, *SyntaxError) {
		this.sc.advance()
		return Token{Kind: kind, Text: string(r), Pos: start}, nil
	}

	switch {
	case r == eof:
		return Token{Kind: TokEOF, Pos: start}, nil
	case r == '{':
		return single(TokLeftBrace)
	case r == '}':
		return single(TokRightBrace)
	case r == '[':
		return single(TokLeftBracket)
	case r == ']':
		return single(TokRightBracket)
	case r == ':':
		return single(TokColon)
	case r == ',':
		return single(TokComma)
	case r == '"':
		return this.lexString()
	case r == '-' || isDigit(r):
		return this.lexNumber()
	case isLetter(r):
		return this.lexLiteral()
	}
	return Token{}, errorAt(start, "unexpected character %s", describe(r))
}

// lexString reads a string token: "..." with JSON escape sequences.
func (this *lexer) lexString() (Token, *SyntaxError) {
	start := this.sc.pos
	this.sc.advance() // opening quote

	for {
		pos := this.sc.pos
		r, err := this.sc.peek()
		if err != nil {
			return Token{}, err
		}
		switch {
		case r == eof:
			return Token{}, errorAt(start, "unterminated string")
		case r == '"':
			this.sc.advance()
			text := string(this.sc.data[start.Offset:this.sc.pos.Offset])
			return Token{Kind: TokString, Text: text, Pos: start}, nil
		case r < 0x20:
			return Token{}, errorAt(pos, "invalid %s in string (must be escaped)", describe(r))
		case r == '\\':
			this.sc.advance()
			if err := this.lexEscape(pos); err != nil {
				return Token{}, err
			}
		default:
			this.sc.advance()
		}
	}
}

// lexEscape reads the part of an escape sequence after the backslash.
// escPos is the position of the backslash.
func (this *lexer) lexEscape(escPos Position) *SyntaxError {
	pos := this.sc.pos
	r, err := this.sc.peek()
	if err != nil {
		return err
	}
	switch r {
	case '"', '\\', '/', 'b', 'f', 'n', 'r', 't':
		this.sc.advance()
		return nil
	case 'u':
		this.sc.advance()
		for i := 0; i < 4; i++ {
			hexPos := this.sc.pos
			h, err := this.sc.peek()
			if err != nil {
				return err
			}
			if !isHexDigit(h) {
				return errorAt(hexPos, "invalid \\u escape: expected hex digit, found %s", describe(h))
			}
			this.sc.advance()
		}
		return nil
	case eof:
		return errorAt(escPos, "unterminated string")
	}
	return errorAt(pos, "invalid escape sequence '\\%c'", r)
}


// lexNumber reads a number: -? (0 | [1-9][0-9]*) (. [0-9]+)? ([eE] [+-]? [0-9]+)?
func (this *lexer) lexNumber() (Token, *SyntaxError) {
	start := this.sc.pos

	// expectDigits consumes one or more digits, or fails with what.
	expectDigits := func(what string) *SyntaxError {
		pos := this.sc.pos
		r, err := this.sc.peek()
		if err != nil {
			return err
		}
		if !isDigit(r) {
			return errorAt(pos, "invalid number: expected digit %s, found %s", what, describe(r))
		}
		for isDigit(r) {
			this.sc.advance()
			if r, err = this.sc.peek(); err != nil {
				return err
			}
		}
		return nil
	}

	r, _ := this.sc.peek()
	if r == '-' {
		this.sc.advance()
		r, _ = this.sc.peek()
	}

	// Integer part.
	if r == '0' {
		this.sc.advance()
		pos := this.sc.pos
		if r, _ = this.sc.peek(); isDigit(r) {
			return Token{}, errorAt(pos, "invalid number: leading zeros are not allowed")
		}
	} else if err := expectDigits("after '-'"); err != nil {
		return Token{}, err
	}

	// Fraction.
	if r, _ = this.sc.peek(); r == '.' {
		this.sc.advance()
		if err := expectDigits("after decimal point"); err != nil {
			return Token{}, err
		}
	}

	// Exponent.
	if r, _ = this.sc.peek(); r == 'e' || r == 'E' {
		this.sc.advance()
		if r, _ = this.sc.peek(); r == '+' || r == '-' {
			this.sc.advance()
		}
		if err := expectDigits("in exponent"); err != nil {
			return Token{}, err
		}
	}

	text := string(this.sc.data[start.Offset:this.sc.pos.Offset])
	return Token{Kind: TokNumber, Text: text, Pos: start}, nil
}

// lexLiteral reads a bare word and checks it is true, false or null.
func (this *lexer) lexLiteral() (Token, *SyntaxError) {
	start := this.sc.pos
	for {
		r, err := this.sc.peek()
		if err != nil {
			return Token{}, err
		}
		if !isLetter(r) && !isDigit(r) && r != '_' {
			break
		}
		this.sc.advance()
	}
	word := string(this.sc.data[start.Offset:this.sc.pos.Offset])
	switch word {
	case "true":
		return Token{Kind: TokTrue, Text: word, Pos: start}, nil
	case "false":
		return Token{Kind: TokFalse, Text: word, Pos: start}, nil
	case "null":
		return Token{Kind: TokNull, Text: word, Pos: start}, nil
	}
	return Token{}, errorAt(start, "invalid literal '%s' (expected true, false or null)", word)
}

// ---------------------------------------------------------------------------
// Parser: tokens -> grammar check (recursive descent)
// ---------------------------------------------------------------------------

// maxDepth bounds the nesting of arrays and objects so that a malicious file
// cannot exhaust the stack.
const maxDepth = 10000

type parser struct {
	lex        *lexer
	tok        Token // current token (one token of look-ahead)
	depth      int
	tokenCount int
	valueCount int
}

func newParser(data []byte) *parser {
	return &parser{lex: newLexer(data)}
}

// advance moves to the next token.
func (p *parser) advance() *SyntaxError {
	tok, err := p.lex.next()
	if err != nil {
		return err
	}
	p.tok = tok
	if tok.Kind != TokEOF {
		p.tokenCount++
	}
	return nil
}

// found describes the current token for error messages.
func (p *parser) found() string {
	switch p.tok.Kind {
	case TokString, TokNumber:
		return fmt.Sprintf("%s %s", p.tok.Kind, p.tok.Text)
	}
	return p.tok.Kind.String()
}

// expect checks the current token has the given kind and moves past it.
func (p *parser) expect(kind TokenKind, context string) *SyntaxError {
	if p.tok.Kind != kind {
		return errorAt(p.tok.Pos, "expected %s %s, found %s", kind, context, p.found())
	}
	return p.advance()
}

// parse validates the whole input: exactly one JSON value, then end of input.
func (p *parser) parse() *SyntaxError {
	if err := p.advance(); err != nil {
		return err
	}
	if p.tok.Kind == TokEOF {
		return errorAt(p.tok.Pos, "empty input, expected a JSON value")
	}
	if err := p.parseValue(); err != nil {
		return err
	}
	if p.tok.Kind != TokEOF {
		return errorAt(p.tok.Pos, "unexpected %s after the end of the JSON value", p.found())
	}
	return nil
}

// value = object | array | string | number | true | false | null
func (p *parser) parseValue() *SyntaxError {
	p.valueCount++
	switch p.tok.Kind {
	case TokLeftBrace:
		return p.parseObject()
	case TokLeftBracket:
		return p.parseArray()
	case TokString, TokNumber, TokTrue, TokFalse, TokNull:
		return p.advance()
	}
	return errorAt(p.tok.Pos, "expected a value, found %s", p.found())
}

// object = '{' [ string ':' value { ',' string ':' value } ] '}'
func (p *parser) parseObject() *SyntaxError {
	open := p.tok.Pos
	if err := p.enter(open); err != nil {
		return err
	}
	defer p.leave()

	if err := p.advance(); err != nil { // '{'
		return err
	}
	if p.tok.Kind == TokRightBrace {
		return p.advance()
	}
	for {
		if p.tok.Kind != TokString {
			if p.tok.Kind == TokEOF {
				return errorAt(open, "unclosed object (missing '}')")
			}
			return errorAt(p.tok.Pos, "expected string as object key, found %s", p.found())
		}
		if err := p.advance(); err != nil { // key
			return err
		}
		if err := p.expect(TokColon, "after object key"); err != nil {
			return err
		}
		if err := p.parseValue(); err != nil {
			return err
		}

		switch p.tok.Kind {
		case TokComma:
			comma := p.tok.Pos
			if err := p.advance(); err != nil {
				return err
			}
			if p.tok.Kind == TokRightBrace {
				return errorAt(comma, "trailing comma before '}' is not allowed")
			}
		case TokRightBrace:
			return p.advance()
		case TokEOF:
			return errorAt(open, "unclosed object (missing '}')")
		default:
			return errorAt(p.tok.Pos, "expected ',' or '}' in object, found %s", p.found())
		}
	}
}

// array = '[' [ value { ',' value } ] ']'
func (p *parser) parseArray() *SyntaxError {
	open := p.tok.Pos
	if err := p.enter(open); err != nil {
		return err
	}
	defer p.leave()

	if err := p.advance(); err != nil { // '['
		return err
	}
	if p.tok.Kind == TokRightBracket {
		return p.advance()
	}
	for {
		if p.tok.Kind == TokEOF {
			return errorAt(open, "unclosed array (missing ']')")
		}
		if err := p.parseValue(); err != nil {
			return err
		}

		switch p.tok.Kind {
		case TokComma:
			comma := p.tok.Pos
			if err := p.advance(); err != nil {
				return err
			}
			if p.tok.Kind == TokRightBracket {
				return errorAt(comma, "trailing comma before ']' is not allowed")
			}
		case TokRightBracket:
			return p.advance()
		case TokEOF:
			return errorAt(open, "unclosed array (missing ']')")
		default:
			return errorAt(p.tok.Pos, "expected ',' or ']' in array, found %s", p.found())
		}
	}
}

func (p *parser) enter(pos Position) *SyntaxError {
	p.depth++
	if p.depth > maxDepth {
		return errorAt(pos, "nesting too deep (more than %d levels)", maxDepth)
	}
	return nil
}

func (p *parser) leave() { p.depth-- }
