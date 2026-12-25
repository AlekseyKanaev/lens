package generator

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/config"
)

func TestGeneratedPresence(t *testing.T) {
	var model, tests strings.Builder
	model.WriteString("package sample\n")
	tests.WriteString("package sample\nimport \"encoding/json\"\nimport \"testing\"\n")
	for _, n := range []int{0, 1, 63, 64, 65, 127, 128} {
		name := fmt.Sprintf("Root%d", n)
		fmt.Fprintf(&model, "//lens:generate\ntype %s struct {\n", name)
		fmt.Fprintf(&tests, `func Test%[1]s(t *testing.T) {
	check := func(src *%[1]s, want %[1]sView, wantJSON string) {
		t.Helper()
		v := Lens%[1]s(src)
		if v != want || v.IsNil() != (src == nil) {
			t.Fatalf("got %%+v, want %%+v", v, want)
		}
		if data, err := json.Marshal(v); err != nil || string(data) != wantJSON {
			t.Fatalf("got %%s, %%v, want %%s", data, err, wantJSON)
		}
		for i, match := range []bool{`, name)
		for i := range n {
			fmt.Fprintf(&model, "F%d bool `lens:\"show,omitempty\"`\n", i)
			fmt.Fprintf(&tests, "v.HasF%d() == (src != nil && src.F%d),\n", i, i)
		}
		model.WriteString("}\n")
		tests.WriteString(`} {
			if !match { t.Fatalf("HasF%d() disagrees with source", i) }
		}
	}
`)
		fmt.Fprintf(&tests, "check(nil, %sView{%s}, \"null\")\n", name, presenceBit(n, n))
		fmt.Fprintf(&tests, "check(&%s{}, %sView{}, \"{}\")\n", name, name)
		// Isolate each boundary bit so an alias across words cannot pass.
		for _, i := range []int{0, 62, 63, 64, 126, 127} {
			if i < n {
				field := fmt.Sprintf("F%d:true", i)
				fmt.Fprintf(&tests, "check(&%s{%s}, %sView{%s, %s}, `{\"F%d\":true}`)\n",
					name, field, name, field, presenceBit(n, i), i)
			}
		}
		if n == 65 {
			tests.WriteString(`check(&Root65{F0:true,F63:true,F64:true},
				Root65View{F0:true,F63:true,F64:true, presence:[2]uint64{1 | 1<<63, 1}},
				"{\"F0\":true,\"F63\":true,\"F64\":true}")
`)
		}
		tests.WriteString("}\n")
	}

	// A standalone module with no requirements also verifies that simple
	// projections compile without importing the Lens runtime.
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/sample\n\ngo 1.24.0\n")
	write("model.go", model.String())
	cfg := config.Config{API: "functions", Slog: false}
	code := render(t, dir, cfg)
	if bytes.Contains(code, []byte(`"log/slog"`)) {
		t.Fatal("generated a slog dependency with slog disabled")
	}
	write("generated.go", string(code))
	write("presence_test.go", tests.String())
	cmd := exec.CommandContext(t.Context(), "go", "test", ".")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated presence checks: %v\n%s", err, out)
	}
}

// Bit n represents a nil root when there is a spare bit in the last word.
func presenceBit(n, bit int) string {
	switch {
	case bit == n && n%64 == 0:
		return "nilRoot:true"
	case n <= 64:
		return fmt.Sprintf("presence:1<<%d", bit)
	default:
		return fmt.Sprintf("presence:[2]uint64{%d:1<<%d}", bit/64, bit%64)
	}
}
