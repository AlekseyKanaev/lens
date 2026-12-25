// Package parser parses Lens field rules and Go struct tags at generation time.
// It does not resolve Go types, invoke functions, or interpret field values.
package parser

import "fmt"

// Rule contains one complete field policy. Options always belong to the
// outer field, even when the last step operates on a collection element.
type Rule struct {
	Expr      Expr
	Name      string
	OmitEmpty bool
}

// Excluded reports whether the entire field has an explicit "-" decision.
func (r *Rule) Excluded() bool { return r.Expr.Kind == Exclude }

type Kind uint8

const (
	Exclude Kind = iota + 1
	Chain
	Sequence
	Map
)

// Expr is a chain, a collection rule, or an explicit exclusion.
// A sequence has Elem, and a map has both Key and Elem, even for a skipped side.
type Expr struct {
	Kind  Kind
	Steps []Step
	Key   *Expr
	Elem  *Expr
}

type Action string

const (
	Show      Action = "show"
	Redact    Action = "redact"
	Length    Action = "len"
	Present   Action = "present"
	Text      Action = "text"
	Hex       Action = "hex"
	Base64    Action = "base64"
	Mask      Action = "mask"
	MaskEmail Action = "mask=email"
	RFC3339   Action = "format=rfc3339"
	Millis    Action = "format=ms"
	Custom    Action = "@"
)

// Step is a single operation. Only Mask uses Prefix and Suffix. Only Custom
// uses Function and Args. Offset is a zero-based byte index in the decoded rule.
type Step struct {
	Action   Action
	Offset   int
	Prefix   int
	Suffix   int
	Function string
	Args     []Argument
}

// Argument preserves literal spellings such as 001 until the function's
// signature is known. A quoted argument is always a decoded string.
type Argument struct {
	Value  string
	Quoted bool
}

// SyntaxError identifies the first invalid byte in the decoded rule.
// Offset may point just past the last byte for an incomplete rule.
type SyntaxError struct {
	Offset int
	Reason string
}

func (e *SyntaxError) Error() string {
	return fmt.Sprintf("byte %d: %s", e.Offset+1, e.Reason)
}
