// Package optional compares three handwritten models of Lens-generated views.
// Each projector checks the source before transforming its fields.
package optional

import (
	"encoding/json"
	"log/slog"
	"strings"
	"time"
)

type Request struct {
	ID      int64         `json:"id" lens:"show"`
	Token   string        `json:"token" lens:"mask,omitempty"`
	Label   string        `json:"label" lens:"@trim,omitempty"`
	Latency time.Duration `lens:"format=ms,name=latency_ms,omitempty"`
	Consent *bool         `json:"consent" lens:"show,omitempty"`
}

func trim(s string) string { return strings.TrimSpace(s) }

// A. Each non-nil pointer owns a projected scalar.
type PointerView struct {
	ID      int64   `json:"id"`
	Token   *string `json:"token,omitempty"`
	Label   *string `json:"label,omitempty"`
	Latency *int64  `json:"latency_ms,omitempty"`
	Consent *bool   `json:"consent,omitempty"`
}

func ptr[T any](value T) *T { return &value }

func WithPointers(in Request) PointerView {
	v := PointerView{ID: in.ID}
	if in.Token != "" {
		v.Token = ptr("***")
	}
	if in.Label != "" {
		v.Label = ptr(trim(in.Label))
	}
	if in.Latency != 0 {
		v.Latency = ptr(in.Latency.Milliseconds())
	}
	if in.Consent != nil {
		v.Consent = ptr(*in.Consent)
	}
	return v
}

// B. Each scalar is stored inline with its own presence bit.
type Optional[T any] struct {
	Value T
	Set   bool
}

func some[T any](value T) Optional[T] { return Optional[T]{Value: value, Set: true} }

func (o Optional[T]) IsZero() bool { return !o.Set }

func (o Optional[T]) MarshalJSON() ([]byte, error) {
	if !o.Set {
		return []byte("null"), nil
	}
	return json.Marshal(o.Value)
}

type OptionalView struct {
	ID      int64            `json:"id"`
	Token   Optional[string] `json:"token,omitzero"`
	Label   Optional[string] `json:"label,omitzero"`
	Latency Optional[int64]  `json:"latency_ms,omitzero"`
	Consent Optional[bool]   `json:"consent,omitzero"`
}

func WithOptionals(in Request) OptionalView {
	v := OptionalView{ID: in.ID}
	if in.Token != "" {
		v.Token = some("***")
	}
	if in.Label != "" {
		v.Label = some(trim(in.Label))
	}
	if in.Latency != 0 {
		v.Latency = some(in.Latency.Milliseconds())
	}
	if in.Consent != nil {
		v.Consent = some(*in.Consent)
	}
	return v
}

// C. Keep scalar field access and store all the presence bits together.
type FlagView struct {
	ID      int64
	Token   string
	Label   string
	Latency int64
	Consent bool

	hasToken, hasLabel, hasLatency, hasConsent bool
}

func WithFlags(in Request) FlagView {
	v := FlagView{ID: in.ID}
	if in.Token != "" {
		v.Token, v.hasToken = "***", true
	}
	if in.Label != "" {
		v.Label, v.hasLabel = trim(in.Label), true
	}
	if in.Latency != 0 {
		v.Latency, v.hasLatency = in.Latency.Milliseconds(), true
	}
	if in.Consent != nil {
		v.Consent, v.hasConsent = *in.Consent, true
	}
	return v
}

func when[T any](set bool, p *T) *T {
	if set {
		return p
	}
	return nil
}

// Build a temporary JSON shape only at encoding time. All pointers refer
// to the projected value. The standard library handles string escaping.
func (v FlagView) MarshalJSON() ([]byte, error) {
	return json.Marshal(PointerView{
		ID:      v.ID,
		Token:   when(v.hasToken, &v.Token),
		Label:   when(v.hasLabel, &v.Label),
		Latency: when(v.hasLatency, &v.Latency),
		Consent: when(v.hasConsent, &v.Consent),
	})
}

// Each variant sends precisely the same attributes through slog.
func (v PointerView) LogValue() slog.Value {
	return group(v.ID, v.Token, v.Label, v.Latency, v.Consent)
}

func (v OptionalView) LogValue() slog.Value {
	return group(v.ID, when(v.Token.Set, &v.Token.Value), when(v.Label.Set, &v.Label.Value),
		when(v.Latency.Set, &v.Latency.Value), when(v.Consent.Set, &v.Consent.Value))
}

func (v FlagView) LogValue() slog.Value {
	return group(v.ID, when(v.hasToken, &v.Token), when(v.hasLabel, &v.Label),
		when(v.hasLatency, &v.Latency), when(v.hasConsent, &v.Consent))
}

func group(id int64, token, label *string, latency *int64, consent *bool) slog.Value {
	attrs := make([]slog.Attr, 0, 5)
	attrs = append(attrs, slog.Int64("id", id))
	if token != nil {
		attrs = append(attrs, slog.String("token", *token))
	}
	if label != nil {
		attrs = append(attrs, slog.String("label", *label))
	}
	if latency != nil {
		attrs = append(attrs, slog.Int64("latency_ms", *latency))
	}
	if consent != nil {
		attrs = append(attrs, slog.Bool("consent", *consent))
	}
	return slog.GroupValue(attrs...)
}
