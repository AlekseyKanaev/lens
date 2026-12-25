// Command run builds concrete fixtures in a temporary directory, then passes
// its arguments to go test. Use -source to inspect the generated Go code.
// A leading -local builds each bitset word in a local variable first.
package main

import (
	"bytes"
	_ "embed"
	"fmt"
	"go/format"
	"os"
	"os/exec"
	"path/filepath"
)

//go:embed testdata/harness_test.go
var harness string

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	args := os.Args[1:]
	local := len(args) > 0 && args[0] == "-local"
	if local {
		args = args[1:]
	}
	var out bytes.Buffer
	out.WriteString(harness)
	for _, n := range []int{16, 64, 128} {
		generate(&out, n, local)
	}
	source, err := format.Source(out.Bytes())
	if err != nil {
		return err
	}
	if len(args) == 1 && args[0] == "-source" {
		_, err := os.Stdout.Write(source)
		return err
	}
	dir, err := os.MkdirTemp("", "lens-presence-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
	}()
	path := filepath.Join(dir, "presence_test.go")
	if err := os.WriteFile(path, source, 0600); err != nil {
		return err
	}
	args = append([]string{"test"}, args...)
	cmd := exec.Command("go", append(args, path)...)
	cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
	return cmd.Run()
}

// All generated fields, bit positions, JSON keys and slog keys are constants.
// The only differences between a pair are presence storage, writes and reads.
func generate(out *bytes.Buffer, n int, local bool) {
	emit := func(s string, args ...any) { fmt.Fprintf(out, s+"\n", args...) }
	emit("type input%d struct { ID int64", n)
	for i := 1; i <= n; i++ {
		emit("F%d time.Duration", i)
	}
	emit("}")
	emit("func inputFor%d(row []time.Duration) input%d { return input%d{ID:42,", n, n, n)
	for i := 1; i <= n; i++ {
		emit("F%d: row[%d],", i, i-1)
	}
	emit("} }")

	for _, layout := range []string{"Bool", "Bits"} {
		name := fmt.Sprintf("%s%d", layout, n)
		emit("type %s struct { ID int64", name)
		for i := 1; i <= n; i++ {
			emit("F%d int64", i)
		}
		if layout == "Bool" {
			for i := 1; i <= n; i++ {
				emit("hasF%d bool", i)
			}
		} else if n <= 64 {
			emit("presence uint64")
		} else {
			emit("presence [%d]uint64", (n+63)/64)
		}
		emit("}")

		// Generate the two operations from the same field-to-bit mapping.
		emit("func project%s(in *input%d) (v %s) { v.ID = in.ID", name, n, name)
		accumulate := local && layout == "Bits"
		if accumulate {
			for j := range (n + 63) / 64 {
				emit("var bits%d uint64", j)
			}
		}
		for i := 1; i <= n; i++ {
			emit("if in.F%d != 0 { v.F%d = in.F%d.Milliseconds()", i, i, i)
			if layout == "Bool" {
				emit("v.hasF%d = true", i)
			} else if accumulate {
				emit("bits%d |= 1 << %d", (i-1)/64, (i-1)%64)
			} else {
				emit("%s |= 1 << %d", word(n, i), (i-1)%64)
			}
			emit("}")
		}
		if accumulate {
			for j := range (n + 63) / 64 {
				emit("%s = bits%d", word(n, 64*j+1), j)
			}
		}
		emit("return }")
		for i := 1; i <= n; i++ {
			emit("func (v *%s) HasF%d() bool {", name, i)
			if layout == "Bool" {
				emit("return v.hasF%d }", i)
			} else {
				emit("return %s & (1 << %d) != 0 }", word(n, i), (i-1)%64)
			}
		}

		emit("func scan%s(v *%s) int { sum := 0", name, name)
		for i := 1; i <= n; i++ {
			emit("if v.HasF%d() { sum += %d }", i, i)
		}
		emit("return sum }")

		// This fixture has only fixed ASCII keys and signed integer values.
		emit("func (v %s) MarshalJSON() ([]byte,error) {", name)
		emit("buf := make([]byte,0,%d)", 16+12*n)
		emit("buf = append(buf, %q...)", `{"id":`)
		emit("buf = strconv.AppendInt(buf, v.ID, 10)")
		for i := 1; i <= n; i++ {
			emit("if v.HasF%d() { buf = append(buf, %q...); buf = strconv.AppendInt(buf, v.F%d, 10) }", i, fmt.Sprintf(`,"f%d":`, i), i)
		}
		emit("return append(buf,'}'), nil }")

		emit("func (v %s) LogValue() slog.Value {", name)
		emit("attrs := make([]slog.Attr,0,%d)", n+1)
		emit("attrs = append(attrs, slog.Int64(\"id\", v.ID))")
		for i := 1; i <= n; i++ {
			emit("if v.HasF%d() { attrs = append(attrs, slog.Int64(\"f%d\", v.F%d)) }", i, i, i)
		}
		emit("return slog.GroupValue(attrs...) }")

		emit("func Test%s(t *testing.T) { check(t,%d,inputFor%d,project%s,scan%s) }", name, n, n, name, name)
	}
	emit("func BenchmarkPresence%d(b *testing.B) {", n)
	emit("benchmark(b, %d, inputFor%d, projectBool%d, scanBool%d, projectBits%d, scanBits%d) }", n, n, n, n, n, n)
}

func word(n, i int) string {
	if n <= 64 {
		return "v.presence"
	}
	return fmt.Sprintf("v.presence[%d]", (i-1)/64)
}
