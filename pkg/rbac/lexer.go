package rbac

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
)

// TokenType represents the type of a token.
type TokenType int

const (
	// Special tokens
	ILLEGAL TokenType = iota
	EOF

	// Identifiers and literals
	IDENT  // doc, user, fieldname
	STRING // "hello"
	NUMBER // 123, 123.45
	BOOL   // true, false
	NULL   // null

	// Delimiters
	DOT      // .
	LPAREN   // (
	RPAREN   // )
	LBRACKET // [
	RBRACKET // ]
	COMMA    // ,

	// Logical operators
	AND // &&
	OR  // ||
	NOT // !

	// Comparison operators
	EQ  // ==
	NEQ // !=
	GT  // >
	GTE // >=
	LT  // <
	LTE // <=

	// Keywords
	IN // in
)

var tokenNames = map[TokenType]string{
	ILLEGAL:  "ILLEGAL",
	EOF:      "EOF",
	IDENT:    "IDENT",
	STRING:   "STRING",
	NUMBER:   "NUMBER",
	BOOL:     "BOOL",
	NULL:     "NULL",
	DOT:      "DOT",
	LPAREN:   "LPAREN",
	RPAREN:   "RPAREN",
	LBRACKET: "LBRACKET",
	RBRACKET: "RBRACKET",
	COMMA:    "COMMA",
	AND:      "AND",
	OR:       "OR",
	NOT:      "NOT",
	EQ:       "EQ",
	NEQ:      "NEQ",
	GT:       "GT",
	GTE:      "GTE",
	LT:       "LT",
	LTE:      "LTE",
	IN:       "IN",
}

func (t TokenType) String() string {
	if name, ok := tokenNames[t]; ok {
		return name
	}
	return fmt.Sprintf("TokenType(%d)", t)
}

// Token represents a lexical token.
type Token struct {
	Type    TokenType
	Literal string
	Pos     int // Position in input string
}

func (t Token) String() string {
	return fmt.Sprintf("Token{Type: %s, Literal: %q, Pos: %d}", t.Type, t.Literal, t.Pos)
}

// Lexer tokenizes an RBAC expression string.
type Lexer struct {
	input   string
	pos     int  // current position in input
	readPos int  // current reading position (after current char)
	ch      byte // current char under examination
}

// NewLexer creates a new Lexer for the given input.
func NewLexer(input string) *Lexer {
	l := &Lexer{input: input}
	l.readChar()
	return l
}

// readChar reads the next character and advances the position.
func (l *Lexer) readChar() {
	if l.readPos >= len(l.input) {
		l.ch = 0 // ASCII NUL signifies EOF
	} else {
		l.ch = l.input[l.readPos]
	}
	l.pos = l.readPos
	l.readPos++
}

// peekChar returns the next character without advancing.
func (l *Lexer) peekChar() byte {
	if l.readPos >= len(l.input) {
		return 0
	}
	return l.input[l.readPos]
}

// skipWhitespace skips any whitespace characters.
func (l *Lexer) skipWhitespace() {
	for l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r' {
		l.readChar()
	}
}

// NextToken returns the next token from the input.
func (l *Lexer) NextToken() Token {
	l.skipWhitespace()

	var tok Token
	tok.Pos = l.pos

	switch l.ch {
	case '.':
		tok = Token{Type: DOT, Literal: ".", Pos: l.pos}
	case '(':
		tok = Token{Type: LPAREN, Literal: "(", Pos: l.pos}
	case ')':
		tok = Token{Type: RPAREN, Literal: ")", Pos: l.pos}
	case '[':
		tok = Token{Type: LBRACKET, Literal: "[", Pos: l.pos}
	case ']':
		tok = Token{Type: RBRACKET, Literal: "]", Pos: l.pos}
	case ',':
		tok = Token{Type: COMMA, Literal: ",", Pos: l.pos}
	case '&':
		if l.peekChar() == '&' {
			pos := l.pos
			l.readChar()
			tok = Token{Type: AND, Literal: "&&", Pos: pos}
		} else {
			tok = Token{Type: ILLEGAL, Literal: string(l.ch), Pos: l.pos}
		}
	case '|':
		if l.peekChar() == '|' {
			pos := l.pos
			l.readChar()
			tok = Token{Type: OR, Literal: "||", Pos: pos}
		} else {
			tok = Token{Type: ILLEGAL, Literal: string(l.ch), Pos: l.pos}
		}
	case '!':
		if l.peekChar() == '=' {
			pos := l.pos
			l.readChar()
			tok = Token{Type: NEQ, Literal: "!=", Pos: pos}
		} else {
			tok = Token{Type: NOT, Literal: "!", Pos: l.pos}
		}
	case '=':
		if l.peekChar() == '=' {
			pos := l.pos
			l.readChar()
			tok = Token{Type: EQ, Literal: "==", Pos: pos}
		} else {
			tok = Token{Type: ILLEGAL, Literal: string(l.ch), Pos: l.pos}
		}
	case '>':
		if l.peekChar() == '=' {
			pos := l.pos
			l.readChar()
			tok = Token{Type: GTE, Literal: ">=", Pos: pos}
		} else {
			tok = Token{Type: GT, Literal: ">", Pos: l.pos}
		}
	case '<':
		if l.peekChar() == '=' {
			pos := l.pos
			l.readChar()
			tok = Token{Type: LTE, Literal: "<=", Pos: pos}
		} else {
			tok = Token{Type: LT, Literal: "<", Pos: l.pos}
		}
	case '"', '\'':
		tok.Type = STRING
		tok.Literal = l.readString(l.ch)
		tok.Pos = l.pos - len(tok.Literal) - 1
		return tok // Don't readChar again
	case 0:
		tok = Token{Type: EOF, Literal: "", Pos: l.pos}
	default:
		if isLetter(l.ch) || l.ch == '$' {
			tok.Literal = l.readIdentifier()
			tok.Type = lookupIdent(tok.Literal)
			tok.Pos = l.pos - len(tok.Literal)
			return tok // Don't readChar again
		} else if isDigit(l.ch) || (l.ch == '-' && isDigit(l.peekChar())) {
			tok.Literal = l.readNumber()
			tok.Type = NUMBER
			tok.Pos = l.pos - len(tok.Literal)
			return tok // Don't readChar again
		} else {
			tok = Token{Type: ILLEGAL, Literal: string(l.ch), Pos: l.pos}
		}
	}

	l.readChar()
	return tok
}

// readIdentifier reads an identifier (including $ for special variables).
func (l *Lexer) readIdentifier() string {
	pos := l.pos
	// First character can be letter, underscore, or $ (for special vars)
	if isLetter(l.ch) || l.ch == '_' || l.ch == '$' {
		l.readChar()
	}
	// Subsequent characters can be letter, digit, or underscore
	for isLetter(l.ch) || isDigit(l.ch) || l.ch == '_' {
		l.readChar()
	}
	return l.input[pos:l.pos]
}

// readNumber reads a number (integer or float).
func (l *Lexer) readNumber() string {
	pos := l.pos

	// Handle negative numbers
	if l.ch == '-' {
		l.readChar()
	}

	// Read integer part
	for isDigit(l.ch) {
		l.readChar()
	}

	// Check for decimal point
	if l.ch == '.' && isDigit(l.peekChar()) {
		l.readChar() // consume '.'
		for isDigit(l.ch) {
			l.readChar()
		}
	}

	return l.input[pos:l.pos]
}

// readString reads a string literal (handles both single and double quotes).
func (l *Lexer) readString(quote byte) string {
	var sb strings.Builder
	l.readChar() // skip opening quote

	for l.ch != quote && l.ch != 0 {
		if l.ch == '\\' {
			l.readChar()
			switch l.ch {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			case 'r':
				sb.WriteByte('\r')
			case '\\':
				sb.WriteByte('\\')
			case '"':
				sb.WriteByte('"')
			case '\'':
				sb.WriteByte('\'')
			default:
				sb.WriteByte(l.ch)
			}
		} else {
			sb.WriteByte(l.ch)
		}
		l.readChar()
	}

	l.readChar() // skip closing quote
	return sb.String()
}

// lookupIdent determines if an identifier is a keyword.
func lookupIdent(ident string) TokenType {
	switch ident {
	case "true", "false":
		return BOOL
	case "null":
		return NULL
	case "in":
		return IN
	case "not":
		return IDENT // "not" is handled specially in parser for "not in"
	default:
		return IDENT
	}
}

func isLetter(ch byte) bool {
	return unicode.IsLetter(rune(ch)) || ch == '_'
}

func isDigit(ch byte) bool {
	return '0' <= ch && ch <= '9'
}

// Tokenize returns all tokens from the input.
func (l *Lexer) Tokenize() ([]Token, error) {
	var tokens []Token
	for {
		tok := l.NextToken()
		tokens = append(tokens, tok)
		if tok.Type == EOF {
			break
		}
		if tok.Type == ILLEGAL {
			return tokens, fmt.Errorf("illegal token %q at position %d", tok.Literal, tok.Pos)
		}
	}
	return tokens, nil
}

// ParseNumber converts a number token literal to float64.
func ParseNumber(literal string) (float64, error) {
	return strconv.ParseFloat(literal, 64)
}

// ParseBool converts a bool token literal to bool.
func ParseBool(literal string) bool {
	return literal == "true"
}
