// jsonParser validates the syntax of a JSON file without using a JSON library.
//
// The work is split in three layers:
//
//   Scanner (tokenizer): reads the file one character (code point) at a time
//                        and tracks the line and column of each character.
//   Lexer:               groups characters into JSON tokens ({ } [ ] : ,
//                        strings, numbers, true, false, null).
//   Parser:              checks that the token stream follows the JSON grammar
//                        (RFC 8259) using recursive descent.
//
// Any syntax error is reported with its line number and column position.

using System;
using System.Diagnostics;
using System.IO;
using System.Text;
using System.Threading;

namespace JsonParserNetFramework
{
    internal static class Program
    {
        // The parser is recursive, so it runs on a thread with a large stack
        // to reach MaxDepth without a (fatal) StackOverflowException.
        private const int ParserStackSize = 256 * 1024 * 1024;

        private static int Main(string[] args)
        {
            var stopwatch = Stopwatch.StartNew();
            try
            {
                // Show non-ASCII characters (and "µs") correctly in the console.
                Console.OutputEncoding = Encoding.UTF8;
            }
            catch (IOException)
            {
                // No console attached: keep the default encoding.
            }
            int exitCode = Run(args);
            int exitCode2 = Run(args);
            int exitCode3 = Run(args);
            int exitCode4 = Run(args);
            int exitCode5 = Run(args);
            Console.WriteLine("Duration: " + FormatDuration(stopwatch.Elapsed));
            return exitCode;
        }

        // Run does the work and returns the process exit code: 0 for valid JSON,
        // 1 for a syntax error, 2 for a usage or file error.
        private static int Run(string[] args)
        {
            if (args.Length != 1)
            {
                Console.Error.WriteLine("Usage: {0} <file.json>", AppDomain.CurrentDomain.FriendlyName);
                return 2;
            }
            string fileName = args[0];

            byte[] data;
            try
            {
                data = File.ReadAllBytes(fileName);
            }
            catch (Exception ex)
            {
                Console.Error.WriteLine("Error: cannot read file \"{0}\": {1}", fileName, ex.Message);
                return 2;
            }

            // Ignore a UTF-8 byte order mark, which many Windows editors add.
            if (data.Length >= 3 && data[0] == 0xEF && data[1] == 0xBB && data[2] == 0xBF)
            {
                var withoutBom = new byte[data.Length - 3];
                Buffer.BlockCopy(data, 3, withoutBom, 0, withoutBom.Length);
                data = withoutBom;
            }

            var parser = new Parser(data);
            SyntaxErrorException error = null;
            var thread = new Thread(() =>
            {
                try
                {
                    parser.Parse();
                }
                catch (SyntaxErrorException ex)
                {
                    error = ex;
                }
            }, ParserStackSize);
            thread.Start();
            thread.Join();

            if (error != null)
            {
                Console.Error.WriteLine("{0}: {1}", fileName, error.Format(data));
                return 1;
            }

            Trace.Log(string.Format("{0}: valid JSON ({1} tokens, {2} values)",
                fileName, parser.TokenCount, parser.ValueCount));
            return 0;
        }

        // FormatDuration prints a duration with a unit that suits its size.
        private static string FormatDuration(TimeSpan d)
        {
            double ms = d.TotalMilliseconds;
            if (ms < 1) return (ms * 1000).ToString("0.###") + "µs";
            if (ms < 1000) return ms.ToString("0.###") + "ms";
            return d.TotalSeconds.ToString("0.###") + "s";
        }
    }

    // -----------------------------------------------------------------------
    // Trace: same behavior as the fgo/trace Go package
    // -----------------------------------------------------------------------

    internal static class Trace
    {
        private const string LogFilePath = @"c:\temp\go.log";

        // Log appends the given string, prefixed with a timestamp, to
        // c:\temp\go.log and prints it.
        public static bool Log(string s)
        {
            string line = string.Format("[{0:yyyy-MM-dd HH:mm:ss.fff}]{1}", DateTime.Now, s);
            try
            {
                using (var writer = new StreamWriter(LogFilePath, true, new UTF8Encoding(false)))
                {
                    Console.WriteLine(line);
                    writer.Write(line + "\n");
                }
                return true;
            }
            catch (IOException)
            {
                return false;
            }
            catch (UnauthorizedAccessException)
            {
                return false;
            }
        }
    }

    // -----------------------------------------------------------------------
    // Errors
    // -----------------------------------------------------------------------

    // Position is a location in the input.
    internal struct Position
    {
        public int Offset; // byte offset
        public int Line;   // 1-based
        public int Col;    // 1-based, in characters

        public Position(int offset, int line, int col)
        {
            Offset = offset;
            Line = line;
            Col = col;
        }
    }

    // SyntaxErrorException describes a JSON syntax error and where it happened.
    internal sealed class SyntaxErrorException : Exception
    {
        public string Msg { get; }
        public int Line { get; }   // 1-based line number
        public int Col { get; }    // 1-based column, counted in characters (not bytes)
        public int Offset { get; } // byte offset of the error in the input

        public SyntaxErrorException(Position pos, string msg)
            : base(string.Format("syntax error at line {0}, column {1}: {2}", pos.Line, pos.Col, msg))
        {
            Msg = msg;
            Line = pos.Line;
            Col = pos.Col;
            Offset = pos.Offset;
        }

        // Format returns the error message followed by the offending line and
        // a caret under the error column.
        public string Format(byte[] data)
        {
            int lineStart = Offset;
            while (lineStart > 0 && data[lineStart - 1] != (byte)'\n')
            {
                lineStart--;
            }
            int lineEnd = lineStart;
            while (lineEnd < data.Length && data[lineEnd] != (byte)'\n')
            {
                lineEnd++;
            }
            string lineText = Encoding.UTF8.GetString(data, lineStart, lineEnd - lineStart).TrimEnd('\r');
            // Tabs would misalign the caret, so show them as single spaces.
            lineText = lineText.Replace('\t', ' ');
            return Message + "\n" + lineText + "\n" + new string(' ', Col - 1) + "^";
        }
    }

    // -----------------------------------------------------------------------
    // Scanner (tokenizer): characters with line/column tracking
    // -----------------------------------------------------------------------

    internal sealed class Scanner
    {
        public const int Eof = -1;

        private readonly byte[] _data;
        private Position _pos;

        public Scanner(byte[] data)
        {
            _data = data;
            _pos = new Position(0, 1, 1);
        }

        public byte[] Data { get { return _data; } }

        public Position Pos { get { return _pos; } }

        // Peek returns the current character (a Unicode code point) without
        // consuming it, or Eof. It throws if the input is not valid UTF-8.
        public int Peek()
        {
            if (_pos.Offset >= _data.Length)
            {
                return Eof;
            }
            byte b = _data[_pos.Offset];
            if (b < 0x80)
            {
                return b;
            }
            int size;
            int r = DecodeUtf8(_data, _pos.Offset, out size);
            if (r < 0)
            {
                throw new SyntaxErrorException(_pos, string.Format("invalid UTF-8 byte 0x{0:X2}", b));
            }
            return r;
        }

        // Advance consumes the current character and updates the line and column.
        public void Advance()
        {
            if (_pos.Offset >= _data.Length)
            {
                return;
            }
            byte b = _data[_pos.Offset];
            if (b < 0x80)
            {
                _pos.Offset++;
            }
            else
            {
                int size;
                DecodeUtf8(_data, _pos.Offset, out size);
                _pos.Offset += size;
            }
            if (b == (byte)'\n')
            {
                _pos.Line++;
                _pos.Col = 1;
            }
            else
            {
                _pos.Col++;
            }
        }

        // DecodeUtf8 decodes the UTF-8 sequence starting at offset and returns
        // its code point, or -1 (with size 1) if the sequence is invalid:
        // bad lead or continuation byte, truncated, overlong, surrogate, or
        // above U+10FFFF.
        private static int DecodeUtf8(byte[] data, int offset, out int size)
        {
            size = 1;
            byte b0 = data[offset];
            int count;
            int cp;
            int min;
            if (b0 < 0x80)
            {
                return b0;
            }
            if ((b0 & 0xE0) == 0xC0)
            {
                count = 2; cp = b0 & 0x1F; min = 0x80;
            }
            else if ((b0 & 0xF0) == 0xE0)
            {
                count = 3; cp = b0 & 0x0F; min = 0x800;
            }
            else if ((b0 & 0xF8) == 0xF0)
            {
                count = 4; cp = b0 & 0x07; min = 0x10000;
            }
            else
            {
                return -1;
            }
            if (offset + count > data.Length)
            {
                return -1;
            }
            for (int i = 1; i < count; i++)
            {
                byte b = data[offset + i];
                if ((b & 0xC0) != 0x80)
                {
                    return -1;
                }
                cp = (cp << 6) | (b & 0x3F);
            }
            if (cp < min || cp > 0x10FFFF || (cp >= 0xD800 && cp <= 0xDFFF))
            {
                return -1;
            }
            size = count;
            return cp;
        }
    }

    // -----------------------------------------------------------------------
    // Lexer: characters -> tokens
    // -----------------------------------------------------------------------

    internal enum TokenKind
    {
        Eof,
        LeftBrace,
        RightBrace,
        LeftBracket,
        RightBracket,
        Colon,
        Comma,
        String,
        Number,
        True,
        False,
        Null,
    }

    internal struct Token
    {
        public TokenKind Kind;
        public string Text; // raw text of the token as it appears in the input
        public Position Pos;

        public Token(TokenKind kind, string text, Position pos)
        {
            Kind = kind;
            Text = text;
            Pos = pos;
        }

        public static string Describe(TokenKind kind)
        {
            switch (kind)
            {
                case TokenKind.Eof: return "end of input";
                case TokenKind.LeftBrace: return "'{'";
                case TokenKind.RightBrace: return "'}'";
                case TokenKind.LeftBracket: return "'['";
                case TokenKind.RightBracket: return "']'";
                case TokenKind.Colon: return "':'";
                case TokenKind.Comma: return "','";
                case TokenKind.String: return "string";
                case TokenKind.Number: return "number";
                case TokenKind.True: return "'true'";
                case TokenKind.False: return "'false'";
                case TokenKind.Null: return "'null'";
            }
            return "unknown token";
        }
    }

    internal sealed class Lexer
    {
        private readonly Scanner _sc;

        public Lexer(byte[] data)
        {
            _sc = new Scanner(data);
        }

        private static bool IsDigit(int r) { return r >= '0' && r <= '9'; }

        private static bool IsHexDigit(int r)
        {
            return IsDigit(r) || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F');
        }

        private static bool IsLetter(int r) { return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z'); }

        // DescribeChar returns a printable description of a character for
        // error messages.
        private static string DescribeChar(int r)
        {
            if (r == Scanner.Eof) return "end of input";
            if (r == '\n') return "newline";
            if (r == '\r') return "carriage return";
            if (r == '\t') return "tab";
            if (r < 0x20) return string.Format("control character U+{0:X4}", r);
            return "'" + char.ConvertFromUtf32(r) + "'";
        }

        private string TextFrom(Position start)
        {
            return Encoding.UTF8.GetString(_sc.Data, start.Offset, _sc.Pos.Offset - start.Offset);
        }

        // SkipWhitespace skips the four whitespace characters JSON allows.
        private void SkipWhitespace()
        {
            while (true)
            {
                int r = _sc.Peek();
                if (r != ' ' && r != '\t' && r != '\n' && r != '\r')
                {
                    return;
                }
                _sc.Advance();
            }
        }

        // Next returns the next token from the input.
        public Token Next()
        {
            SkipWhitespace();
            Position start = _sc.Pos;
            int r = _sc.Peek();

            switch (r)
            {
                case Scanner.Eof: return new Token(TokenKind.Eof, "", start);
                case '{': return Single(TokenKind.LeftBrace, r, start);
                case '}': return Single(TokenKind.RightBrace, r, start);
                case '[': return Single(TokenKind.LeftBracket, r, start);
                case ']': return Single(TokenKind.RightBracket, r, start);
                case ':': return Single(TokenKind.Colon, r, start);
                case ',': return Single(TokenKind.Comma, r, start);
                case '"': return LexString();
            }
            if (r == '-' || IsDigit(r))
            {
                return LexNumber();
            }
            if (IsLetter(r))
            {
                return LexLiteral();
            }
            throw new SyntaxErrorException(start, "unexpected character " + DescribeChar(r));
        }

        private Token Single(TokenKind kind, int r, Position start)
        {
            _sc.Advance();
            return new Token(kind, ((char)r).ToString(), start);
        }

        // LexString reads a string token: "..." with JSON escape sequences.
        private Token LexString()
        {
            Position start = _sc.Pos;
            _sc.Advance(); // opening quote

            while (true)
            {
                Position pos = _sc.Pos;
                int r = _sc.Peek();
                if (r == Scanner.Eof)
                {
                    throw new SyntaxErrorException(start, "unterminated string");
                }
                if (r == '"')
                {
                    _sc.Advance();
                    return new Token(TokenKind.String, TextFrom(start), start);
                }
                if (r < 0x20)
                {
                    throw new SyntaxErrorException(pos,
                        string.Format("invalid {0} in string (must be escaped)", DescribeChar(r)));
                }
                _sc.Advance();
                if (r == '\\')
                {
                    LexEscape(pos);
                }
            }
        }

        // LexEscape reads the part of an escape sequence after the backslash.
        // escPos is the position of the backslash.
        private void LexEscape(Position escPos)
        {
            Position pos = _sc.Pos;
            int r = _sc.Peek();
            switch (r)
            {
                case '"':
                case '\\':
                case '/':
                case 'b':
                case 'f':
                case 'n':
                case 'r':
                case 't':
                    _sc.Advance();
                    return;
                case 'u':
                    _sc.Advance();
                    for (int i = 0; i < 4; i++)
                    {
                        Position hexPos = _sc.Pos;
                        int h = _sc.Peek();
                        if (!IsHexDigit(h))
                        {
                            throw new SyntaxErrorException(hexPos,
                                "invalid \\u escape: expected hex digit, found " + DescribeChar(h));
                        }
                        _sc.Advance();
                    }
                    return;
                case Scanner.Eof:
                    throw new SyntaxErrorException(escPos, "unterminated string");
            }
            throw new SyntaxErrorException(pos, "invalid escape sequence '\\" + char.ConvertFromUtf32(r) + "'");
        }

        // ExpectDigits consumes one or more digits, or throws with what.
        private void ExpectDigits(string what)
        {
            Position pos = _sc.Pos;
            int r = _sc.Peek();
            if (!IsDigit(r))
            {
                throw new SyntaxErrorException(pos,
                    string.Format("invalid number: expected digit {0}, found {1}", what, DescribeChar(r)));
            }
            while (IsDigit(r))
            {
                _sc.Advance();
                r = _sc.Peek();
            }
        }

        // LexNumber reads a number: -? (0 | [1-9][0-9]*) (. [0-9]+)? ([eE] [+-]? [0-9]+)?
        private Token LexNumber()
        {
            Position start = _sc.Pos;

            int r = _sc.Peek();
            if (r == '-')
            {
                _sc.Advance();
                r = _sc.Peek();
            }

            // Integer part.
            if (r == '0')
            {
                _sc.Advance();
                Position pos = _sc.Pos;
                if (IsDigit(_sc.Peek()))
                {
                    throw new SyntaxErrorException(pos, "invalid number: leading zeros are not allowed");
                }
            }
            else
            {
                ExpectDigits("after '-'");
            }

            // Fraction.
            if (_sc.Peek() == '.')
            {
                _sc.Advance();
                ExpectDigits("after decimal point");
            }

            // Exponent.
            r = _sc.Peek();
            if (r == 'e' || r == 'E')
            {
                _sc.Advance();
                r = _sc.Peek();
                if (r == '+' || r == '-')
                {
                    _sc.Advance();
                }
                ExpectDigits("in exponent");
            }

            return new Token(TokenKind.Number, TextFrom(start), start);
        }

        // LexLiteral reads a bare word and checks it is true, false or null.
        private Token LexLiteral()
        {
            Position start = _sc.Pos;
            while (true)
            {
                int r = _sc.Peek();
                if (!IsLetter(r) && !IsDigit(r) && r != '_')
                {
                    break;
                }
                _sc.Advance();
            }
            string word = TextFrom(start);
            switch (word)
            {
                case "true": return new Token(TokenKind.True, word, start);
                case "false": return new Token(TokenKind.False, word, start);
                case "null": return new Token(TokenKind.Null, word, start);
            }
            throw new SyntaxErrorException(start,
                string.Format("invalid literal '{0}' (expected true, false or null)", word));
        }
    }

    // -----------------------------------------------------------------------
    // Parser: tokens -> grammar check (recursive descent)
    // -----------------------------------------------------------------------

    internal sealed class Parser
    {
        // MaxDepth bounds the nesting of arrays and objects so that a
        // malicious file cannot exhaust the stack.
        private const int MaxDepth = 10000;

        private readonly Lexer _lex;
        private Token _tok; // current token (one token of look-ahead)
        private int _depth;

        public Parser(byte[] data)
        {
            _lex = new Lexer(data);
        }

        public int TokenCount { get; private set; }

        public int ValueCount { get; private set; }

        // Advance moves to the next token.
        private void Advance()
        {
            _tok = _lex.Next();
            if (_tok.Kind != TokenKind.Eof)
            {
                TokenCount++;
            }
        }

        // Found describes the current token for error messages.
        private string Found()
        {
            if (_tok.Kind == TokenKind.String || _tok.Kind == TokenKind.Number)
            {
                return Token.Describe(_tok.Kind) + " " + _tok.Text;
            }
            return Token.Describe(_tok.Kind);
        }

        private SyntaxErrorException Error(Position pos, string msg)
        {
            return new SyntaxErrorException(pos, msg);
        }

        // Expect checks the current token has the given kind and moves past it.
        private void Expect(TokenKind kind, string context)
        {
            if (_tok.Kind != kind)
            {
                throw Error(_tok.Pos, string.Format("expected {0} {1}, found {2}",
                    Token.Describe(kind), context, Found()));
            }
            Advance();
        }

        // Parse validates the whole input: exactly one JSON value, then end of input.
        public void Parse()
        {
            Advance();
            if (_tok.Kind == TokenKind.Eof)
            {
                throw Error(_tok.Pos, "empty input, expected a JSON value");
            }
            ParseValue();
            if (_tok.Kind != TokenKind.Eof)
            {
                throw Error(_tok.Pos, string.Format("unexpected {0} after the end of the JSON value", Found()));
            }
        }

        // value = object | array | string | number | true | false | null
        private void ParseValue()
        {
            ValueCount++;
            switch (_tok.Kind)
            {
                case TokenKind.LeftBrace:
                    ParseObject();
                    return;
                case TokenKind.LeftBracket:
                    ParseArray();
                    return;
                case TokenKind.String:
                case TokenKind.Number:
                case TokenKind.True:
                case TokenKind.False:
                case TokenKind.Null:
                    Advance();
                    return;
            }
            throw Error(_tok.Pos, "expected a value, found " + Found());
        }

        // object = '{' [ string ':' value { ',' string ':' value } ] '}'
        private void ParseObject()
        {
            Position open = _tok.Pos;
            Enter(open);

            Advance(); // '{'
            if (_tok.Kind == TokenKind.RightBrace)
            {
                Advance();
                Leave();
                return;
            }
            while (true)
            {
                if (_tok.Kind != TokenKind.String)
                {
                    if (_tok.Kind == TokenKind.Eof)
                    {
                        throw Error(open, "unclosed object (missing '}')");
                    }
                    throw Error(_tok.Pos, "expected string as object key, found " + Found());
                }
                Advance(); // key
                Expect(TokenKind.Colon, "after object key");
                ParseValue();

                switch (_tok.Kind)
                {
                    case TokenKind.Comma:
                        Position comma = _tok.Pos;
                        Advance();
                        if (_tok.Kind == TokenKind.RightBrace)
                        {
                            throw Error(comma, "trailing comma before '}' is not allowed");
                        }
                        break;
                    case TokenKind.RightBrace:
                        Advance();
                        Leave();
                        return;
                    case TokenKind.Eof:
                        throw Error(open, "unclosed object (missing '}')");
                    default:
                        throw Error(_tok.Pos, "expected ',' or '}' in object, found " + Found());
                }
            }
        }

        // array = '[' [ value { ',' value } ] ']'
        private void ParseArray()
        {
            Position open = _tok.Pos;
            Enter(open);

            Advance(); // '['
            if (_tok.Kind == TokenKind.RightBracket)
            {
                Advance();
                Leave();
                return;
            }
            while (true)
            {
                if (_tok.Kind == TokenKind.Eof)
                {
                    throw Error(open, "unclosed array (missing ']')");
                }
                ParseValue();

                switch (_tok.Kind)
                {
                    case TokenKind.Comma:
                        Position comma = _tok.Pos;
                        Advance();
                        if (_tok.Kind == TokenKind.RightBracket)
                        {
                            throw Error(comma, "trailing comma before ']' is not allowed");
                        }
                        break;
                    case TokenKind.RightBracket:
                        Advance();
                        Leave();
                        return;
                    case TokenKind.Eof:
                        throw Error(open, "unclosed array (missing ']')");
                    default:
                        throw Error(_tok.Pos, "expected ',' or ']' in array, found " + Found());
                }
            }
        }

        private void Enter(Position pos)
        {
            _depth++;
            if (_depth > MaxDepth)
            {
                throw Error(pos, string.Format("nesting too deep (more than {0} levels)", MaxDepth));
            }
        }

        private void Leave()
        {
            _depth--;
        }
    }
}
