package parser

import (
	"go/token"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Bound the recursive descent independently of the size of a struct tag.
const maxDepth = 256

// Parse reads one decoded Lens tag value, without its key or outer Go quotes.
func Parse(value string) (*Rule, error) {
	if !utf8.ValidString(value) {
		return nil, &SyntaxError{0, "rule must be valid UTF-8"}
	}
	p := reader{s: value}
	expr, err := p.expr(0)
	if err != nil {
		return nil, err
	}
	r := &Rule{Expr: *expr}
	if r.Excluded() && p.i != len(value) {
		return nil, p.err("'-' must stand alone")
	}
	for p.take(",") {
		switch {
		case p.take("name="):
			if r.Name != "" {
				return nil, p.err("duplicate name option")
			}
			start := p.i
			name := p.word()
			if name == "" || strings.IndexFunc(name, func(c rune) bool {
				return unicode.IsSpace(c) || unicode.IsControl(c) || c == '\\'
			}) >= 0 {
				return nil, &SyntaxError{start, "expected a nonempty output name without whitespace or control characters"}
			}
			r.Name = name
		case p.take("omitempty"):
			if r.OmitEmpty {
				return nil, p.err("duplicate omitempty option")
			}
			r.OmitEmpty = true
		default:
			return nil, p.err("expected name= or omitempty after the last step")
		}
	}
	if p.i != len(value) {
		return nil, p.err("unexpected token after rule")
	}
	return r, nil
}

type reader struct {
	s string
	i int
}

func (p *reader) err(reason string) error { return &SyntaxError{p.i, reason} }

func (p *reader) take(prefix string) bool {
	if !strings.HasPrefix(p.s[p.i:], prefix) {
		return false
	}
	p.i += len(prefix)
	return true
}

// word stops at structural punctuation. Quoted arguments are consumed whole
// by argument, before looking for a comma, pipe or closing map bracket.
func (p *reader) word() string {
	s := p.s[p.i:]
	if end := strings.IndexAny(s, ",=|[]\""); end >= 0 {
		s = s[:end]
	}
	p.i += len(s)
	return s
}

func (p *reader) expr(depth int) (*Expr, error) {
	if depth > maxDepth {
		return nil, p.err("collection nesting exceeds 256 levels")
	}
	switch {
	case p.take("-"):
		return &Expr{Kind: Exclude}, nil
	case p.take("[]"):
		elem, err := p.expr(depth + 1)
		if err != nil {
			return nil, err
		}
		if elem.Kind == Exclude {
			return nil, p.err("cannot omit individual sequence elements")
		}
		return &Expr{Kind: Sequence, Elem: elem}, nil
	case p.take("map["):
		key, err := p.expr(depth + 1)
		if err != nil {
			return nil, err
		}
		if !p.take("]") {
			return nil, p.err("expected ']' after map key rule")
		}
		elem, err := p.expr(depth + 1)
		if err != nil {
			return nil, err
		}
		if key.Kind == Exclude && elem.Kind == Exclude {
			return nil, p.err("a map must include a key or value")
		}
		return &Expr{Kind: Map, Key: key, Elem: elem}, nil
	default:
		return p.chain()
	}
}

func (p *reader) chain() (*Expr, error) {
	expr := &Expr{Kind: Chain}
	for {
		step, err := p.step()
		if err != nil {
			return nil, err
		}
		if len(expr.Steps) != 0 && step.Action != Custom && step.Action != Mask && step.Action != MaskEmail {
			return nil, &SyntaxError{step.Offset, "only a custom function or final mask can follow a pipe"}
		}
		expr.Steps = append(expr.Steps, step)
		if !p.take("|") {
			return expr, nil
		}
		switch step.Action {
		case Text, Hex, Base64, Custom:
			// A conversion may start the chain. A custom function may continue it.
		case Mask, MaskEmail:
			return nil, &SyntaxError{p.i - 1, "mask must be the final step"}
		default:
			return nil, &SyntaxError{p.i - 1, "this action must stand alone"}
		}
	}
}

func (p *reader) step() (Step, error) {
	step := Step{Offset: p.i}
	word := p.word()
	switch Action(word) {
	case Show, Redact, Length, Present, Text, Hex, Base64:
		step.Action = Action(word)
	case Mask:
		step.Action = Mask
		if p.take("=") {
			if p.take("email") {
				step.Action = MaskEmail
			} else {
				n, err := p.count()
				if err != nil {
					return Step{}, err
				}
				step.Prefix, step.Suffix = n, n
				if p.i+1 < len(p.s) && p.s[p.i] == ',' && isDigit(p.s[p.i+1]) {
					p.i++
					step.Suffix, err = p.count()
					if err != nil {
						return Step{}, err
					}
				}
			}
		}
	case "format":
		if !p.take("=") {
			return Step{}, p.err("format requires ms or rfc3339")
		}
		start := p.i
		switch p.word() {
		case "ms":
			step.Action = Millis
		case "rfc3339":
			step.Action = RFC3339
		default:
			return Step{}, &SyntaxError{start, "expected ms or rfc3339"}
		}
	case "":
		return Step{}, p.err("expected an action")
	default:
		fn, ok := strings.CutPrefix(word, "@")
		if !ok {
			return Step{}, &SyntaxError{step.Offset, "unknown action"}
		}
		if !token.IsIdentifier(fn) || fn == "_" {
			return Step{}, &SyntaxError{step.Offset, "expected a local function name after '@'"}
		}
		step.Action, step.Function = Custom, fn
		if p.take("=") {
			args, err := p.arguments()
			if err != nil {
				return Step{}, err
			}
			step.Args = args
		}
	}
	return step, nil
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func (p *reader) count() (int, error) {
	start := p.i
	n, err := strconv.ParseUint(p.word(), 10, strconv.IntSize-1)
	if err != nil {
		return 0, &SyntaxError{start, "expected a nonnegative decimal mask count that fits int"}
	}
	return int(n), nil
}

func (p *reader) arguments() ([]Argument, error) {
	var args []Argument
	for {
		start := p.i
		var arg Argument
		if strings.HasPrefix(p.s[p.i:], `"`) {
			value, n, err := quoted(p.s[p.i:])
			if err != nil {
				return nil, p.err("invalid quoted string argument")
			}
			p.i += n
			arg = Argument{Value: value, Quoted: true}
		} else {
			value := p.word()
			if value == "omitempty" || !bareLiteral(value) {
				return nil, &SyntaxError{start, "expected a literal argument (quote strings containing punctuation or spaces)"}
			}
			arg.Value = value
		}
		args = append(args, arg)
		tail := p.s[p.i:]
		// Options terminate the argument list. Leave their comma for Parse.
		if !strings.HasPrefix(tail, ",") || strings.HasPrefix(tail, ",name=") || omitOption(tail) {
			return args, nil
		}
		p.i++
	}
}

// A literal like "omitemptySuffix" is still a valid positional argument.
func omitOption(tail string) bool {
	rest, ok := strings.CutPrefix(tail, ",omitempty")
	return ok && (rest == "" || rest[0] == ',')
}

func bareLiteral(s string) bool {
	if token.IsIdentifier(s) {
		return true
	}
	if len(s) > 0 && (s[0] == '-' || s[0] == '+') {
		s = s[1:]
	}
	for i := 0; i < len(s); i++ {
		if !isDigit(s[i]) {
			return false
		}
	}
	return s != ""
}

// quoted consumes one double-quoted Go string, including escaped quotes.
func quoted(s string) (string, int, error) {
	prefix, err := strconv.QuotedPrefix(s)
	if err != nil {
		return "", 0, err
	}
	value, err := strconv.Unquote(prefix)
	return value, len(prefix), err
}
