// Package rbac provides the RBAC engine and expression parser.
package rbac

import (
	"fmt"
	"strings"
)

// Node is the interface for all AST nodes.
type Node interface {
	// String returns a string representation of the node for debugging.
	String() string
}

// Expression is the interface for all expression nodes.
type Expression interface {
	Node
	exprNode()
}

// BinaryExpr represents a binary expression (&&, ||).
type BinaryExpr struct {
	Left     Expression
	Operator TokenType // AND or OR
	Right    Expression
}

func (b *BinaryExpr) exprNode() {}

func (b *BinaryExpr) String() string {
	op := "&&"
	if b.Operator == OR {
		op = "||"
	}
	return fmt.Sprintf("(%s %s %s)", b.Left.String(), op, b.Right.String())
}

// UnaryExpr represents a unary expression (!).
type UnaryExpr struct {
	Operator TokenType // NOT
	Operand  Expression
}

func (u *UnaryExpr) exprNode() {}

func (u *UnaryExpr) String() string {
	return fmt.Sprintf("(!%s)", u.Operand.String())
}

// ComparisonExpr represents a comparison expression (==, !=, >, >=, <, <=).
type ComparisonExpr struct {
	Left     Expression
	Operator TokenType // EQ, NEQ, GT, GTE, LT, LTE
	Right    Expression
}

func (c *ComparisonExpr) exprNode() {}

func (c *ComparisonExpr) String() string {
	var op string
	switch c.Operator {
	case EQ:
		op = "=="
	case NEQ:
		op = "!="
	case GT:
		op = ">"
	case GTE:
		op = ">="
	case LT:
		op = "<"
	case LTE:
		op = "<="
	}
	return fmt.Sprintf("(%s %s %s)", c.Left.String(), op, c.Right.String())
}

// InExpr represents an "in" or "not in" expression.
type InExpr struct {
	Left    Expression
	Right   Expression
	Negated bool // true for "not in"
}

func (i *InExpr) exprNode() {}

func (i *InExpr) String() string {
	if i.Negated {
		return fmt.Sprintf("(%s not in %s)", i.Left.String(), i.Right.String())
	}
	return fmt.Sprintf("(%s in %s)", i.Left.String(), i.Right.String())
}

// Reference represents a document or user field reference.
type Reference struct {
	Root string   // "doc" or "user"
	Path []string // field path, e.g., ["created_by"] or ["$subordinates"]
}

func (r *Reference) exprNode() {}

func (r *Reference) String() string {
	return fmt.Sprintf("%s.%s", r.Root, strings.Join(r.Path, "."))
}

// FullPath returns the complete path including the root.
func (r *Reference) FullPath() string {
	return r.String()
}

// Literal represents a literal value (string, number, boolean, null).
type Literal struct {
	Value interface{} // string, float64, bool, or nil
}

func (l *Literal) exprNode() {}

func (l *Literal) String() string {
	switch v := l.Value.(type) {
	case string:
		return fmt.Sprintf("%q", v)
	case nil:
		return "null"
	default:
		return fmt.Sprintf("%v", v)
	}
}

// ArrayExpr represents an array literal.
type ArrayExpr struct {
	Elements []Expression
}

func (a *ArrayExpr) exprNode() {}

func (a *ArrayExpr) String() string {
	elems := make([]string, len(a.Elements))
	for i, elem := range a.Elements {
		elems[i] = elem.String()
	}
	return fmt.Sprintf("[%s]", strings.Join(elems, ", "))
}
