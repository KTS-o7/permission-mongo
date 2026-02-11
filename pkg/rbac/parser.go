package rbac

import (
	"fmt"
)

// ParseError represents a parsing error with position information.
type ParseError struct {
	Message  string
	Position int
	Token    Token
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("parse error at position %d: %s (token: %s)", e.Position, e.Message, e.Token.Literal)
}

// Parser parses RBAC expression tokens into an AST.
type Parser struct {
	lexer   *Lexer
	curTok  Token
	peekTok Token
	errors  []error
}

// NewParser creates a new Parser for the given input.
func NewParser(input string) *Parser {
	p := &Parser{
		lexer: NewLexer(input),
	}
	// Read two tokens to initialize curTok and peekTok
	p.nextToken()
	p.nextToken()
	return p
}

// nextToken advances to the next token.
func (p *Parser) nextToken() {
	p.curTok = p.peekTok
	p.peekTok = p.lexer.NextToken()
}

// curTokenIs checks if the current token is of the given type.
func (p *Parser) curTokenIs(t TokenType) bool {
	return p.curTok.Type == t
}

// peekTokenIs checks if the peek token is of the given type.
func (p *Parser) peekTokenIs(t TokenType) bool {
	return p.peekTok.Type == t
}

// expectPeek advances if the peek token matches, otherwise returns an error.
func (p *Parser) expectPeek(t TokenType) error {
	if p.peekTokenIs(t) {
		p.nextToken()
		return nil
	}
	return &ParseError{
		Message:  fmt.Sprintf("expected %s, got %s", t, p.peekTok.Type),
		Position: p.peekTok.Pos,
		Token:    p.peekTok,
	}
}

// Parse parses the entire expression and returns the AST.
func (p *Parser) Parse() (Expression, error) {
	expr, err := p.parseExpression()
	if err != nil {
		return nil, err
	}

	// Ensure we've consumed all tokens
	if !p.curTokenIs(EOF) {
		return nil, &ParseError{
			Message:  fmt.Sprintf("unexpected token after expression: %s", p.curTok.Type),
			Position: p.curTok.Pos,
			Token:    p.curTok,
		}
	}

	return expr, nil
}

// parseExpression parses the top-level expression (or_expr).
func (p *Parser) parseExpression() (Expression, error) {
	return p.parseOrExpr()
}

// parseOrExpr parses: or_expr = and_expr { "||" and_expr }
func (p *Parser) parseOrExpr() (Expression, error) {
	left, err := p.parseAndExpr()
	if err != nil {
		return nil, err
	}

	for p.curTokenIs(OR) {
		op := p.curTok.Type
		p.nextToken()

		right, err := p.parseAndExpr()
		if err != nil {
			return nil, err
		}

		left = &BinaryExpr{
			Left:     left,
			Operator: op,
			Right:    right,
		}
	}

	return left, nil
}

// parseAndExpr parses: and_expr = unary { "&&" unary }
func (p *Parser) parseAndExpr() (Expression, error) {
	left, err := p.parseUnary()
	if err != nil {
		return nil, err
	}

	for p.curTokenIs(AND) {
		op := p.curTok.Type
		p.nextToken()

		right, err := p.parseUnary()
		if err != nil {
			return nil, err
		}

		left = &BinaryExpr{
			Left:     left,
			Operator: op,
			Right:    right,
		}
	}

	return left, nil
}

// parseUnary parses: unary = "!" unary | primary
func (p *Parser) parseUnary() (Expression, error) {
	if p.curTokenIs(NOT) {
		op := p.curTok.Type
		p.nextToken()

		operand, err := p.parseUnary()
		if err != nil {
			return nil, err
		}

		return &UnaryExpr{
			Operator: op,
			Operand:  operand,
		}, nil
	}

	return p.parsePrimary()
}

// parsePrimary parses: primary = comparison | "(" expression ")"
func (p *Parser) parsePrimary() (Expression, error) {
	// Handle parenthesized expressions
	if p.curTokenIs(LPAREN) {
		p.nextToken() // consume '('

		expr, err := p.parseExpression()
		if err != nil {
			return nil, err
		}

		if !p.curTokenIs(RPAREN) {
			return nil, &ParseError{
				Message:  "expected closing parenthesis",
				Position: p.curTok.Pos,
				Token:    p.curTok,
			}
		}
		p.nextToken() // consume ')'

		return expr, nil
	}

	// Otherwise, parse a comparison or operand
	return p.parseComparison()
}

// parseComparison parses: comparison = operand comparator operand | operand "in" operand | operand "not" "in" operand
func (p *Parser) parseComparison() (Expression, error) {
	left, err := p.parseOperand()
	if err != nil {
		return nil, err
	}

	// Check for "in" or "not in"
	if p.curTokenIs(IN) {
		p.nextToken() // consume 'in'

		right, err := p.parseOperand()
		if err != nil {
			return nil, err
		}

		return &InExpr{
			Left:    left,
			Right:   right,
			Negated: false,
		}, nil
	}

	// Check for "not in"
	if p.curTokenIs(IDENT) && p.curTok.Literal == "not" && p.peekTokenIs(IN) {
		p.nextToken() // consume 'not'
		p.nextToken() // consume 'in'

		right, err := p.parseOperand()
		if err != nil {
			return nil, err
		}

		return &InExpr{
			Left:    left,
			Right:   right,
			Negated: true,
		}, nil
	}

	// Check for comparison operators
	if isComparisonOperator(p.curTok.Type) {
		op := p.curTok.Type
		p.nextToken()

		right, err := p.parseOperand()
		if err != nil {
			return nil, err
		}

		return &ComparisonExpr{
			Left:     left,
			Operator: op,
			Right:    right,
		}, nil
	}

	// Just an operand (used in array elements or as a standalone boolean reference)
	return left, nil
}

// parseOperand parses: operand = reference | literal | array
func (p *Parser) parseOperand() (Expression, error) {
	switch p.curTok.Type {
	case IDENT:
		// Check if this is a reference (doc.* or user.*)
		if (p.curTok.Literal == "doc" || p.curTok.Literal == "user") && p.peekTokenIs(DOT) {
			return p.parseReference()
		}
		// Otherwise, treat as a boolean literal if it's true/false
		if p.curTok.Literal == "true" || p.curTok.Literal == "false" {
			val := p.curTok.Literal == "true"
			p.nextToken()
			return &Literal{Value: val}, nil
		}
		// Other identifiers are not valid operands in this grammar
		return nil, &ParseError{
			Message:  fmt.Sprintf("unexpected identifier %q, expected doc.*, user.*, or a literal", p.curTok.Literal),
			Position: p.curTok.Pos,
			Token:    p.curTok,
		}

	case STRING:
		lit := &Literal{Value: p.curTok.Literal}
		p.nextToken()
		return lit, nil

	case NUMBER:
		val, err := ParseNumber(p.curTok.Literal)
		if err != nil {
			return nil, &ParseError{
				Message:  fmt.Sprintf("invalid number: %s", p.curTok.Literal),
				Position: p.curTok.Pos,
				Token:    p.curTok,
			}
		}
		lit := &Literal{Value: val}
		p.nextToken()
		return lit, nil

	case BOOL:
		val := ParseBool(p.curTok.Literal)
		lit := &Literal{Value: val}
		p.nextToken()
		return lit, nil

	case NULL:
		lit := &Literal{Value: nil}
		p.nextToken()
		return lit, nil

	case LBRACKET:
		return p.parseArray()

	default:
		return nil, &ParseError{
			Message:  fmt.Sprintf("unexpected token %s, expected operand", p.curTok.Type),
			Position: p.curTok.Pos,
			Token:    p.curTok,
		}
	}
}

// parseReference parses: reference = ("doc" | "user") "." path
func (p *Parser) parseReference() (Expression, error) {
	root := p.curTok.Literal
	if root != "doc" && root != "user" {
		return nil, &ParseError{
			Message:  fmt.Sprintf("reference must start with 'doc' or 'user', got %q", root),
			Position: p.curTok.Pos,
			Token:    p.curTok,
		}
	}

	p.nextToken() // move past root (doc/user)

	if !p.curTokenIs(DOT) {
		return nil, &ParseError{
			Message:  "expected '.' after reference root",
			Position: p.curTok.Pos,
			Token:    p.curTok,
		}
	}

	path, err := p.parsePath()
	if err != nil {
		return nil, err
	}

	return &Reference{
		Root: root,
		Path: path,
	}, nil
}

// parsePath parses: path = identifier { "." identifier }
func (p *Parser) parsePath() ([]string, error) {
	var path []string

	// Consume the first dot
	if !p.curTokenIs(DOT) {
		return nil, &ParseError{
			Message:  "expected '.' in path",
			Position: p.curTok.Pos,
			Token:    p.curTok,
		}
	}
	p.nextToken()

	// First identifier (can start with $ for special variables)
	if !p.curTokenIs(IDENT) {
		return nil, &ParseError{
			Message:  "expected identifier in path",
			Position: p.curTok.Pos,
			Token:    p.curTok,
		}
	}
	path = append(path, p.curTok.Literal)
	p.nextToken()

	// Continue reading path segments
	for p.curTokenIs(DOT) {
		p.nextToken() // consume '.'

		if !p.curTokenIs(IDENT) {
			return nil, &ParseError{
				Message:  "expected identifier after '.' in path",
				Position: p.curTok.Pos,
				Token:    p.curTok,
			}
		}
		path = append(path, p.curTok.Literal)
		p.nextToken()
	}

	return path, nil
}

// parseArray parses: array = "[" [ expression { "," expression } ] "]"
func (p *Parser) parseArray() (Expression, error) {
	if !p.curTokenIs(LBRACKET) {
		return nil, &ParseError{
			Message:  "expected '['",
			Position: p.curTok.Pos,
			Token:    p.curTok,
		}
	}
	p.nextToken() // consume '['

	var elements []Expression

	// Handle empty array
	if p.curTokenIs(RBRACKET) {
		p.nextToken() // consume ']'
		return &ArrayExpr{Elements: elements}, nil
	}

	// Parse first element
	elem, err := p.parseExpression()
	if err != nil {
		return nil, err
	}
	elements = append(elements, elem)

	// Parse remaining elements
	for p.curTokenIs(COMMA) {
		p.nextToken() // consume ','

		elem, err := p.parseExpression()
		if err != nil {
			return nil, err
		}
		elements = append(elements, elem)
	}

	if !p.curTokenIs(RBRACKET) {
		return nil, &ParseError{
			Message:  "expected ']' or ','",
			Position: p.curTok.Pos,
			Token:    p.curTok,
		}
	}
	p.nextToken() // consume ']'

	return &ArrayExpr{Elements: elements}, nil
}

// isComparisonOperator checks if the token is a comparison operator.
func isComparisonOperator(t TokenType) bool {
	switch t {
	case EQ, NEQ, GT, GTE, LT, LTE:
		return true
	default:
		return false
	}
}

// ParseExpression is a convenience function to parse an expression string.
func ParseExpression(input string) (Expression, error) {
	p := NewParser(input)
	return p.Parse()
}
