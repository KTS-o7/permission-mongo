package rbac

import (
	"testing"
)

func TestLexerBasicTokens(t *testing.T) {
	tests := []struct {
		input    string
		expected []Token
	}{
		{
			input: ".",
			expected: []Token{
				{Type: DOT, Literal: "."},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "()",
			expected: []Token{
				{Type: LPAREN, Literal: "("},
				{Type: RPAREN, Literal: ")"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "[]",
			expected: []Token{
				{Type: LBRACKET, Literal: "["},
				{Type: RBRACKET, Literal: "]"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: ",",
			expected: []Token{
				{Type: COMMA, Literal: ","},
				{Type: EOF, Literal: ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			l := NewLexer(tt.input)
			for i, exp := range tt.expected {
				tok := l.NextToken()
				if tok.Type != exp.Type {
					t.Errorf("token %d: expected type %s, got %s", i, exp.Type, tok.Type)
				}
				if tok.Literal != exp.Literal {
					t.Errorf("token %d: expected literal %q, got %q", i, exp.Literal, tok.Literal)
				}
			}
		})
	}
}

func TestLexerLogicalOperators(t *testing.T) {
	tests := []struct {
		input    string
		expected []Token
	}{
		{
			input: "&&",
			expected: []Token{
				{Type: AND, Literal: "&&"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "||",
			expected: []Token{
				{Type: OR, Literal: "||"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "!",
			expected: []Token{
				{Type: NOT, Literal: "!"},
				{Type: EOF, Literal: ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			l := NewLexer(tt.input)
			for i, exp := range tt.expected {
				tok := l.NextToken()
				if tok.Type != exp.Type {
					t.Errorf("token %d: expected type %s, got %s", i, exp.Type, tok.Type)
				}
				if tok.Literal != exp.Literal {
					t.Errorf("token %d: expected literal %q, got %q", i, exp.Literal, tok.Literal)
				}
			}
		})
	}
}

func TestLexerComparisonOperators(t *testing.T) {
	tests := []struct {
		input    string
		expected []Token
	}{
		{
			input: "==",
			expected: []Token{
				{Type: EQ, Literal: "=="},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "!=",
			expected: []Token{
				{Type: NEQ, Literal: "!="},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: ">",
			expected: []Token{
				{Type: GT, Literal: ">"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: ">=",
			expected: []Token{
				{Type: GTE, Literal: ">="},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "<",
			expected: []Token{
				{Type: LT, Literal: "<"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "<=",
			expected: []Token{
				{Type: LTE, Literal: "<="},
				{Type: EOF, Literal: ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			l := NewLexer(tt.input)
			for i, exp := range tt.expected {
				tok := l.NextToken()
				if tok.Type != exp.Type {
					t.Errorf("token %d: expected type %s, got %s", i, exp.Type, tok.Type)
				}
				if tok.Literal != exp.Literal {
					t.Errorf("token %d: expected literal %q, got %q", i, exp.Literal, tok.Literal)
				}
			}
		})
	}
}

func TestLexerIdentifiers(t *testing.T) {
	tests := []struct {
		input    string
		expected []Token
	}{
		{
			input: "doc",
			expected: []Token{
				{Type: IDENT, Literal: "doc"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "user",
			expected: []Token{
				{Type: IDENT, Literal: "user"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "created_by",
			expected: []Token{
				{Type: IDENT, Literal: "created_by"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "$subordinates",
			expected: []Token{
				{Type: IDENT, Literal: "$subordinates"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "$direct_reports",
			expected: []Token{
				{Type: IDENT, Literal: "$direct_reports"},
				{Type: EOF, Literal: ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			l := NewLexer(tt.input)
			for i, exp := range tt.expected {
				tok := l.NextToken()
				if tok.Type != exp.Type {
					t.Errorf("token %d: expected type %s, got %s", i, exp.Type, tok.Type)
				}
				if tok.Literal != exp.Literal {
					t.Errorf("token %d: expected literal %q, got %q", i, exp.Literal, tok.Literal)
				}
			}
		})
	}
}

func TestLexerKeywords(t *testing.T) {
	tests := []struct {
		input    string
		expected []Token
	}{
		{
			input: "true",
			expected: []Token{
				{Type: BOOL, Literal: "true"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "false",
			expected: []Token{
				{Type: BOOL, Literal: "false"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "null",
			expected: []Token{
				{Type: NULL, Literal: "null"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "in",
			expected: []Token{
				{Type: IN, Literal: "in"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "not",
			expected: []Token{
				{Type: IDENT, Literal: "not"},
				{Type: EOF, Literal: ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			l := NewLexer(tt.input)
			for i, exp := range tt.expected {
				tok := l.NextToken()
				if tok.Type != exp.Type {
					t.Errorf("token %d: expected type %s, got %s", i, exp.Type, tok.Type)
				}
				if tok.Literal != exp.Literal {
					t.Errorf("token %d: expected literal %q, got %q", i, exp.Literal, tok.Literal)
				}
			}
		})
	}
}

func TestLexerStrings(t *testing.T) {
	tests := []struct {
		input    string
		expected []Token
	}{
		{
			input: `"hello"`,
			expected: []Token{
				{Type: STRING, Literal: "hello"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: `'hello'`,
			expected: []Token{
				{Type: STRING, Literal: "hello"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: `"hello world"`,
			expected: []Token{
				{Type: STRING, Literal: "hello world"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: `"hello\nworld"`,
			expected: []Token{
				{Type: STRING, Literal: "hello\nworld"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: `"hello\"world"`,
			expected: []Token{
				{Type: STRING, Literal: "hello\"world"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: `""`,
			expected: []Token{
				{Type: STRING, Literal: ""},
				{Type: EOF, Literal: ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			l := NewLexer(tt.input)
			for i, exp := range tt.expected {
				tok := l.NextToken()
				if tok.Type != exp.Type {
					t.Errorf("token %d: expected type %s, got %s", i, exp.Type, tok.Type)
				}
				if tok.Literal != exp.Literal {
					t.Errorf("token %d: expected literal %q, got %q", i, exp.Literal, tok.Literal)
				}
			}
		})
	}
}

func TestLexerNumbers(t *testing.T) {
	tests := []struct {
		input    string
		expected []Token
	}{
		{
			input: "123",
			expected: []Token{
				{Type: NUMBER, Literal: "123"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "123.45",
			expected: []Token{
				{Type: NUMBER, Literal: "123.45"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "0",
			expected: []Token{
				{Type: NUMBER, Literal: "0"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "-42",
			expected: []Token{
				{Type: NUMBER, Literal: "-42"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			input: "-3.14",
			expected: []Token{
				{Type: NUMBER, Literal: "-3.14"},
				{Type: EOF, Literal: ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			l := NewLexer(tt.input)
			for i, exp := range tt.expected {
				tok := l.NextToken()
				if tok.Type != exp.Type {
					t.Errorf("token %d: expected type %s, got %s", i, exp.Type, tok.Type)
				}
				if tok.Literal != exp.Literal {
					t.Errorf("token %d: expected literal %q, got %q", i, exp.Literal, tok.Literal)
				}
			}
		})
	}
}

func TestLexerCompleteExpressions(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected []Token
	}{
		{
			name:  "simple equality",
			input: "doc.created_by == user.id",
			expected: []Token{
				{Type: IDENT, Literal: "doc"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "created_by"},
				{Type: EQ, Literal: "=="},
				{Type: IDENT, Literal: "user"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "id"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			name:  "and expression",
			input: "doc.company_id == user.tenant_id && doc.created_by == user.id",
			expected: []Token{
				{Type: IDENT, Literal: "doc"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "company_id"},
				{Type: EQ, Literal: "=="},
				{Type: IDENT, Literal: "user"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "tenant_id"},
				{Type: AND, Literal: "&&"},
				{Type: IDENT, Literal: "doc"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "created_by"},
				{Type: EQ, Literal: "=="},
				{Type: IDENT, Literal: "user"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "id"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			name:  "in expression",
			input: "user.id in doc.team_members",
			expected: []Token{
				{Type: IDENT, Literal: "user"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "id"},
				{Type: IN, Literal: "in"},
				{Type: IDENT, Literal: "doc"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "team_members"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			name:  "not in expression",
			input: "user.id not in doc.team_members",
			expected: []Token{
				{Type: IDENT, Literal: "user"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "id"},
				{Type: IDENT, Literal: "not"},
				{Type: IN, Literal: "in"},
				{Type: IDENT, Literal: "doc"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "team_members"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			name:  "special variables",
			input: "doc.created_by in user.$subordinates",
			expected: []Token{
				{Type: IDENT, Literal: "doc"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "created_by"},
				{Type: IN, Literal: "in"},
				{Type: IDENT, Literal: "user"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "$subordinates"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			name:  "negation",
			input: "!(doc.archived == true)",
			expected: []Token{
				{Type: NOT, Literal: "!"},
				{Type: LPAREN, Literal: "("},
				{Type: IDENT, Literal: "doc"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "archived"},
				{Type: EQ, Literal: "=="},
				{Type: BOOL, Literal: "true"},
				{Type: RPAREN, Literal: ")"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			name:  "string comparison",
			input: `doc.status != "deleted"`,
			expected: []Token{
				{Type: IDENT, Literal: "doc"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "status"},
				{Type: NEQ, Literal: "!="},
				{Type: STRING, Literal: "deleted"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			name:  "numeric comparison",
			input: "doc.amount >= 100",
			expected: []Token{
				{Type: IDENT, Literal: "doc"},
				{Type: DOT, Literal: "."},
				{Type: IDENT, Literal: "amount"},
				{Type: GTE, Literal: ">="},
				{Type: NUMBER, Literal: "100"},
				{Type: EOF, Literal: ""},
			},
		},
		{
			name:  "array literal",
			input: `["admin", "editor"]`,
			expected: []Token{
				{Type: LBRACKET, Literal: "["},
				{Type: STRING, Literal: "admin"},
				{Type: COMMA, Literal: ","},
				{Type: STRING, Literal: "editor"},
				{Type: RBRACKET, Literal: "]"},
				{Type: EOF, Literal: ""},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := NewLexer(tt.input)
			for i, exp := range tt.expected {
				tok := l.NextToken()
				if tok.Type != exp.Type {
					t.Errorf("token %d: expected type %s, got %s", i, exp.Type, tok.Type)
				}
				if tok.Literal != exp.Literal {
					t.Errorf("token %d: expected literal %q, got %q", i, exp.Literal, tok.Literal)
				}
			}
		})
	}
}

func TestLexerTokenize(t *testing.T) {
	input := "doc.status == \"active\""
	l := NewLexer(input)
	tokens, err := l.Tokenize()
	if err != nil {
		t.Fatalf("Tokenize failed: %v", err)
	}

	if len(tokens) != 6 {
		t.Fatalf("expected 6 tokens, got %d", len(tokens))
	}

	// Verify last token is EOF
	if tokens[len(tokens)-1].Type != EOF {
		t.Errorf("expected last token to be EOF")
	}
}

func TestLexerIllegalTokens(t *testing.T) {
	tests := []struct {
		input string
	}{
		{"&"}, // single & is illegal
		{"|"}, // single | is illegal
		{"="}, // single = is illegal
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			l := NewLexer(tt.input)
			tok := l.NextToken()
			if tok.Type != ILLEGAL {
				t.Errorf("expected ILLEGAL token, got %s", tok.Type)
			}
		})
	}
}

func TestLexerWhitespaceHandling(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected int // number of non-EOF tokens
	}{
		{
			name:     "spaces",
			input:    "doc . field",
			expected: 3,
		},
		{
			name:     "tabs",
			input:    "doc\t.\tfield",
			expected: 3,
		},
		{
			name:     "newlines",
			input:    "doc\n.\nfield",
			expected: 3,
		},
		{
			name:     "mixed whitespace",
			input:    "  doc  .  field  ",
			expected: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			l := NewLexer(tt.input)
			tokens, err := l.Tokenize()
			if err != nil {
				t.Fatalf("Tokenize failed: %v", err)
			}
			// Subtract 1 for EOF
			if len(tokens)-1 != tt.expected {
				t.Errorf("expected %d non-EOF tokens, got %d", tt.expected, len(tokens)-1)
			}
		})
	}
}

func TestTokenTypeString(t *testing.T) {
	// Ensure String() method works for all token types
	tokenTypes := []TokenType{
		ILLEGAL, EOF, IDENT, STRING, NUMBER, BOOL, NULL,
		DOT, LPAREN, RPAREN, LBRACKET, RBRACKET, COMMA,
		AND, OR, NOT, EQ, NEQ, GT, GTE, LT, LTE, IN,
	}

	for _, tt := range tokenTypes {
		s := tt.String()
		if s == "" {
			t.Errorf("TokenType %d has empty string representation", tt)
		}
	}
}
