// The runner appends the concrete structs, their methods and test entry points.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"math/rand"
	"os"
	"reflect"
	"runtime"
	"strconv"
	"testing"
	"time"
)

const bankSize = 32

// Vary the occupied positions while holding density constant. Both layouts
// use the same rows. Some nonzero inputs project to zero milliseconds.
func rows(n, populated int) [][]time.Duration {
	r := rand.New(rand.NewSource(42))
	bank := make([][]time.Duration, bankSize)
	for i := range bank {
		bank[i] = make([]time.Duration, n)
		for j, k := range r.Perm(n)[:populated] {
			bank[i][k] = time.Duration(j%9)*time.Millisecond + 500*time.Microsecond
		}
	}
	return bank
}

func check[S any, V slog.LogValuer](t *testing.T, n int, makeInput func([]time.Duration) S, project func(*S) V, scan func(*V) int) {
	var zero V
	t.Logf("%T: %d bytes", zero, reflect.TypeOf(zero).Size())
	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, nil))
	verify := func(row []time.Duration) {
		t.Helper()
		expected := map[string]int64{"id": 42}
		var sum int
		for i, d := range row {
			if d != 0 {
				expected["f"+strconv.Itoa(i+1)] = d.Milliseconds()
				sum += i + 1
			}
		}
		in := makeInput(row)
		v := project(&in)
		if got := scan(&v); got != sum {
			t.Fatalf("presence checksum %d, want %d", got, sum)
		}
		encoded, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]int64
		if err := json.Unmarshal(encoded, &fields); err != nil || !maps.Equal(fields, expected) {
			t.Fatalf("JSON %s, want %v", encoded, expected)
		}
		buf.Reset()
		logger.Info("sample", "event", v)
		var logged struct{ Event map[string]int64 }
		if err := json.Unmarshal(buf.Bytes(), &logged); err != nil || !maps.Equal(logged.Event, expected) {
			t.Fatalf("slog %s, want %v", buf.String(), expected)
		}
	}
	// Each bit alone, including the last bit of word 0 and first of word 1.
	for i := range n {
		row := make([]time.Duration, n)
		row[i] = 500 * time.Microsecond
		verify(row)
	}
	for _, k := range []int{0, n / 8, n / 2, n} {
		for _, row := range rows(n, k) {
			verify(row)
		}
	}
}

func benchmark[S any, A, B slog.LogValuer](b *testing.B, n int, makeInput func([]time.Duration) S,
	projectA func(*S) A, scanA func(*A) int, projectB func(*S) B, scanB func(*B) int) {
	for _, tc := range []struct {
		name  string
		count int
	}{
		{"Empty", 0}, {"Sparse", n / 8}, {"Half", n / 2}, {"Full", n},
	} {
		input := make([]S, bankSize)
		for i, row := range rows(n, tc.count) {
			input[i] = makeInput(row)
		}
		for _, stage := range []string{"Project", "Scan", "ProjectJSON", "ProjectSlog"} {
			b.Run(tc.name+"/"+stage, func(b *testing.B) {
				bools := func() { runLayout(b, "Bool", stage, input, projectA, scanA) }
				bits := func() { runLayout(b, "Bits", stage, input, projectB, scanB) }
				if os.Getenv("LENS_BITS_FIRST") == "1" {
					bits()
					bools()
				} else {
					bools()
					bits()
				}
			})
		}
	}
}

func runLayout[S any, V slog.LogValuer](b *testing.B, name, stage string, input []S, project func(*S) V, scan func(*V) int) {
	b.Run(name, func(b *testing.B) {
		b.ReportAllocs()
		i := 0
		switch stage {
		case "Project":
			var out V
			for b.Loop() {
				out = project(&input[i%bankSize])
				i++
			}
			runtime.KeepAlive(out)
		case "Scan":
			views := make([]V, bankSize)
			for j := range views {
				views[j] = project(&input[j])
			}
			sum := 0
			for b.Loop() {
				sum += scan(&views[i%bankSize])
				i++
			}
			runtime.KeepAlive(sum)
		case "ProjectJSON":
			for b.Loop() {
				if _, err := json.Marshal(project(&input[i%bankSize])); err != nil {
					b.Fatal(err)
				}
				i++
			}
		case "ProjectSlog":
			ctx := context.Background()
			logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
			for b.Loop() {
				logger.LogAttrs(ctx, slog.LevelInfo, "sample", slog.Any("event", project(&input[i%bankSize])))
				i++
			}
		}
	})
}
