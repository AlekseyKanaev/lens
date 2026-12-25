package generator

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/config"
	"github.com/AlekseyKanaev/lens/internal/loader"
	"github.com/AlekseyKanaev/lens/internal/resolver"
)

func render(t *testing.T, dir string, cfg config.Config) []byte {
	t.Helper()
	pkg, err := loader.Load(dir, cfg)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := resolver.Resolve(pkg, cfg)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Generate(plan)
	if err != nil {
		t.Fatal(err)
	}
	again, err := Generate(plan)
	if err != nil || !bytes.Equal(data, again) {
		t.Fatalf("generation not deterministic: %v", err)
	}
	return data
}

func TestConfiguredExample(t *testing.T) {
	dir := "../../examples/config"
	cfg, err := config.Load(dir, "", config.Overrides{})
	if err != nil {
		t.Fatal(err)
	}
	data := render(t, dir, cfg)
	golden, err := os.ReadFile(filepath.Join(dir, cfg.Output))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, golden) {
		t.Fatal("example is stale, run go generate ./examples/config from the project root")
	}
	for _, private := range []string{"Password", "lens-all:", "lens-debug:"} {
		if bytes.Contains(data, []byte(private)) {
			t.Errorf("unexpected %q in generated example", private)
		}
	}
}

func TestGeneratedRuntime(t *testing.T) {
	for _, name := range []string{"runtime", "constant", "wire", "strict", "redaction"} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join("testdata", name)
			cfg, err := config.Load(dir, "", config.Overrides{})
			if err != nil {
				t.Fatal(err)
			}
			data := render(t, dir, cfg)
			if name == "constant" {
				for _, pkg := range []string{"encoding/hex", "encoding/base64", "github.com/AlekseyKanaev/lens"} {
					if bytes.Contains(data, []byte(pkg)) {
						t.Errorf("unnecessary import of %s", pkg)
					}
				}
			}
			// Compile the actual generated code with the caller module's
			// runtime. Keep all generated and copied files out of the tree.
			temp := t.TempDir()
			args := []string{"test", "-count=1"}
			for _, file := range []string{"model.go", "behavior_test.go", cfg.Output} {
				src := data
				if file != cfg.Output {
					src, err = os.ReadFile(filepath.Join(dir, file))
					if err != nil {
						t.Fatal(err)
					}
				}
				path := filepath.Join(temp, file)
				if err := os.WriteFile(path, src, 0600); err != nil {
					t.Fatal(err)
				}
				args = append(args, path)
			}
			cmd := exec.CommandContext(t.Context(), "go", args...)
			cmd.Env = append(os.Environ(), "GODEBUG=panicnil=1")
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("generated package: %v\n%s", err, out)
			}
		})
	}
}

func TestGenerateNeedsRoots(t *testing.T) {
	if _, err := Generate(nil); err == nil {
		t.Fatal("nil generation plan accepted")
	}
}
