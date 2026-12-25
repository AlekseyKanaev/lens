package chaining

import (
	"strings"
	"testing"
)

func manualName(value string) string {
	return maskEdges(strings.ToUpper(strings.TrimSpace(value)), 2, 2)
}

func BenchmarkChaining(b *testing.B) {
	compiled, err := compileChain("@trim|@uppercase|mask=2")
	if err != nil {
		b.Fatal(err)
	}
	for _, tc := range []struct{ name, input string }{
		{"Short", "  Jo  "},
		{"Mixed", "  Ada Lovelace  "},
		{"Uppercase", "ADA LOVELACE"},
	} {
		want := manualName(tc.input)
		direct, chained := projectedName(tc.input), compiled.apply(tc.input)
		if direct != want || chained != want {
			b.Fatalf("%s: manual %q, guarded %q, compiled %q", tc.name, want, direct, chained)
		}

		b.Run(tc.name+"/Manual", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				manualName(tc.input)
			}
		})
		b.Run(tc.name+"/GuardedDirect", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				projectedName(tc.input)
			}
		})
		b.Run(tc.name+"/Precompiled", func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				compiled.apply(tc.input)
			}
		})
	}
}
