package generator

import (
	"fmt"
	"go/types"
	"slices"
	"strings"

	"github.com/AlekseyKanaev/lens/internal/analyzer"
	"github.com/AlekseyKanaev/lens/internal/parser"
)

type transformHelper struct {
	name, input string
	steps       analyzer.Chain
}

// Keep simple expressions inline. Each fallible chain has its own boundary,
// so a failed element or map side never aborts its siblings.
func (p *projector) transform(dst, src string, steps analyzer.Chain, suffix string) {
	if fixed := p.replacement(steps); fixed != "" {
		p.line("%s = %s", dst, fixed)
		return
	}
	if !steps.CanFail() {
		for _, s := range steps {
			if s.Action == parser.Hex || s.Action == parser.Base64 {
				src = byteSlice(src, s.Input)
			}
			src = p.builtin(src, s)
		}
		p.line("%s = %s", dst, src)
		return
	}

	name := p.emitter.fresh("lensTransform" + p.view.Name + suffix)
	first := steps[0]
	var input string
	switch first.Action {
	case parser.Text, parser.Hex, parser.Base64:
		// Avoid copying fixed-size arrays into the helper.
		input, src = "[]byte", byteSlice(src, first.Input)
	case parser.Custom:
		// Use the parameter type the caller declared. The source may be
		// an element of an external collection with an unexported type.
		input = p.goType(first.Parameter)
	case parser.MaskEmail:
		input, src = "string", asString(src, first.Input)
	default:
		panic("generator: unknown first step of fallible chain")
	}
	p.line("%s = %s(%s)", dst, name, src)
	p.helpers = append(p.helpers, transformHelper{name, input, steps})
}

func (p projector) transformHelper(h transformHelper) {
	p.locals = make(map[string]int)
	src := p.fresh("input")
	signature := "func " + h.name + "(" + src + " " + h.input + ")"
	var result, done string
	custom := slices.ContainsFunc(h.steps, func(s analyzer.Step) bool { return s.Function != nil })
	if custom {
		result, done = p.fresh("result"), p.fresh("completed")
		p.line("%s (%s string) {", signature, result)
		p.panicGuard(result, done)
	} else {
		p.line("%s string {", signature)
	}
	finish := func(expr string) {
		if custom {
			p.line("%s = %s", result, expr)
			p.line("%s = true", done)
			p.line("return")
		} else {
			p.line("return %s", expr)
		}
	}
	fail := func(condition string) {
		p.line("if %s {", condition)
		finish(p.redactionLiteral)
		p.line("}")
	}
	for _, s := range h.steps {
		switch s.Action {
		case parser.Custom:
			call := p.customCall(s, src)
			src = p.fresh("step")
			if s.Fallible {
				errVar := p.fresh("err")
				p.line("%s, %s := %s", src, errVar, call)
				fail(errVar + " != nil")
			} else {
				p.line("%s := %s", src, call)
			}
		case parser.Text:
			fail("!" + p.use("unicode/utf8") + ".Valid(" + src + ")")
			src = "string(" + src + ")"
		case parser.MaskEmail:
			masked, ok := p.fresh("masked"), p.fresh("ok")
			p.line("%s, %s := %s(%s)", masked, ok, p.runtime("MaskEmail"), src)
			fail("!" + ok)
			src = masked
		default:
			if constantMask(s) {
				// Earlier calls must run even though the last mask is constant.
				p.line("_ = %s", src)
			}
			src = p.builtin(src, s)
		}
	}
	finish(src)
	p.line("}")
	p.line("")
}

// Even panic(nil) with GODEBUG=panicnil=1 must redact this element. Only
// the normal return path sets done, independently of recover's result.
func (p *projector) panicGuard(result, done string) {
	p.line("%s := false", done)
	p.line("defer func() {")
	p.line("if !%s {", done)
	p.line("_ = recover()")
	p.line("%s = %s", result, p.redactionLiteral)
	p.line("}")
	p.line("}()")
}

// Only direct calls to the resolved function may intentionally use a
// predeclared name. Arguments have already been checked by the analyzer.
func (g *emitter) customCall(step analyzer.Step, src string) string {
	name := step.Function.Name()
	g.explicitCalls[name]++
	args := []string{src}
	for _, arg := range step.Args {
		args = append(args, arg.ExactString())
	}
	return name + "(" + strings.Join(args, ", ") + ")"
}

func asString(src string, input types.Type) string {
	if types.Identical(input, types.Typ[types.String]) {
		return src
	}
	return "string(" + src + ")"
}

func byteSlice(src string, input types.Type) string {
	if _, ok := input.Underlying().(*types.Array); ok {
		return src + "[:]"
	}
	return src
}

func constantMask(s analyzer.Step) bool {
	return s.Action == parser.Mask && s.Prefix == 0 && s.Suffix == 0
}

// replacement returns a Go string literal for a constant result, or "".
// Skip infallible byte encodings before a constant mask. Validation and
// user calls still have to run, since they may cause the chain to fail.
func (g *emitter) replacement(steps analyzer.Chain) string {
	if len(steps) == 0 {
		return ""
	}
	if steps[0].Action == parser.Redact {
		return g.redactionLiteral
	}
	if len(steps) == 2 && (steps[0].Action == parser.Hex || steps[0].Action == parser.Base64) {
		steps = steps[1:]
	}
	if len(steps) == 1 && constantMask(steps[0]) {
		return `"***"`
	}
	return ""
}

func (p *projector) builtin(src string, s analyzer.Step) string {
	switch s.Action {
	case parser.Mask:
		if s.Prefix == 0 && s.Suffix == 0 {
			return `"***"`
		}
		return fmt.Sprintf("%s(%s, %d, %d)", p.runtime("Mask"), asString(src, s.Input), s.Prefix, s.Suffix)
	case parser.Length:
		if types.Identical(s.Input.Underlying(), types.Typ[types.String]) {
			return p.use("unicode/utf8") + ".RuneCountInString(" + asString(src, s.Input) + ")"
		}
		return "len(" + src + ")"
	case parser.Present:
		return nonempty(src, s.Input, true)
	case parser.Millis:
		return src + ".Milliseconds()"
	case parser.RFC3339:
		return src + ".UTC().Format(" + p.use("time") + ".RFC3339)"
	case parser.Hex:
		return p.use("encoding/hex") + ".EncodeToString(" + src + ")"
	case parser.Base64:
		return p.use("encoding/base64") + ".StdEncoding.EncodeToString(" + src + ")"
	default:
		panic("generator: unknown built-in transformation")
	}
}
