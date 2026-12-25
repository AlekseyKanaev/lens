package optional

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"reflect"
	"runtime"
	"testing"
	"time"
)

func TestViewSizes(t *testing.T) {
	for _, v := range []any{PointerView{}, OptionalView{}, FlagView{}} {
		t.Logf("%T: %d bytes inline", v, reflect.TypeOf(v).Size())
	}
}

func BenchmarkOptional(b *testing.B) {
	yes, no := true, false
	for _, tc := range []struct {
		name string
		in   Request
	}{
		{"Absent", Request{ID: 42}},
		{"Mixed", Request{ID: 42, Token: "sample", Latency: 5 * time.Millisecond}},
		{"Zero", Request{ID: 42, Label: "   ", Latency: 500 * time.Microsecond, Consent: &no}},
		{"Full", Request{ID: 42, Token: "sample", Label: "  demo  ", Latency: 5 * time.Millisecond, Consent: &yes}},
	} {
		b.Run(tc.name, func(b *testing.B) {
			benchmarkView(b, "Pointers", tc.in, WithPointers)
			benchmarkView(b, "Optional", tc.in, WithOptionals)
			benchmarkView(b, "Flags", tc.in, WithFlags)
		})
	}
}

func benchmarkView[V slog.LogValuer](b *testing.B, name string, in Request, project func(Request) V) {
	// Use a typed result so the projection-only loop never boxes the view.
	b.Run(name+"/Project", func(b *testing.B) {
		b.ReportAllocs()
		var out V
		for b.Loop() {
			out = project(in)
		}
		runtime.KeepAlive(out)
	})

	view := project(in)
	b.Run(name+"/JSON", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := json.Marshal(view); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run(name+"/ProjectJSON", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := json.Marshal(project(in)); err != nil {
				b.Fatal(err)
			}
		}
	})

	// Keep the handler enabled. Discard only the final encoded record.
	ctx := context.Background()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	b.Run(name+"/Slog", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			logger.LogAttrs(ctx, slog.LevelInfo, "request", slog.Any("event", view))
		}
	})
	b.Run(name+"/ProjectSlog", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			logger.LogAttrs(ctx, slog.LevelInfo, "request", slog.Any("event", project(in)))
		}
	})
}
