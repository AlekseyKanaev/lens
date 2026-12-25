package generator

import (
	"go/types"
	"strings"
	"unicode"

	"github.com/AlekseyKanaev/lens/internal/projection"
)

// Both loggers use the same optional key convention for every view in a file.
func (g *emitter) emitLogKey() {
	g.wire.logKey = g.fresh("lensLogKey")
	g.line("func %s(fallback string, key []string) string {", g.wire.logKey)
	g.line("if len(key) > 0 { return key[0] }")
	g.line("return fallback")
	g.line("}")
	g.line("")
}

// Keep log encoding lazy. A disabled logger can skip both building the
// view's group of attributes and serializing its fields.
func (g *emitter) consumers(v *projection.View) {
	if g.plan.JSON {
		g.line("")
		g.line("// JSON encodes the projected view.")
		g.line("func (v %s) JSON() ([]byte, error) { return v.MarshalJSON() }", v.Name)
	}
	if !g.plan.Slog && !g.plan.Zap {
		return
	}
	name := strings.TrimSuffix(v.Name, "View")
	if named, ok := v.Source.(*types.Named); ok {
		name = named.Obj().Name()
	}
	key := logKey(name)
	if g.plan.Slog {
		slog := g.use("log/slog")
		g.line("")
		g.line("// Slog returns a structured attribute using %q or the supplied key.", key)
		g.line("func (v %s) Slog(key ...string) %s.Attr {", v.Name, slog)
		g.line("return %s.Any(%s(%q, key), v)", slog, g.wire.logKey, key)
		g.line("}")
	}
	if g.plan.Zap {
		// Zap's default reflected encoder honors MarshalJSON, including
		// nil roots, inline fields and per-element redaction.
		zap := g.use("go.uber.org/zap")
		g.line("")
		g.line("// Zap returns a structured field using %q or the supplied key.", key)
		g.line("func (v %s) Zap(key ...string) %s.Field {", v.Name, zap)
		g.line("return %s.Reflect(%s(%q, key), v)", zap, g.wire.logKey, key)
		g.line("}")
	}
}

// Lower the leading capital run, leaving the next word intact (HTTPResponse).
func logKey(name string) string {
	runes := []rune(name)
	for i, r := range runes {
		if !unicode.IsUpper(r) || (i > 0 && i+1 < len(runes) && unicode.IsLower(runes[i+1])) {
			break
		}
		runes[i] = unicode.ToLower(r)
	}
	return string(runes)
}
