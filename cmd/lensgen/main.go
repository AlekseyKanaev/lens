// Command lensgen generates and checks typed Lens projections for one Go package.
//
// Run lensgen in the package that declares the source types. Select roots
// with -type, a //lens:generate directive on a type, or a lens.json file.
//
//	lensgen -type User -views audit,debug
//	lensgen -type User -views audit,debug -check
//
// Use -validate to check the model and rules. Use -check to also verify
// the generated file is current. Both modes leave the package unchanged.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/AlekseyKanaev/lens/internal/config"
	"github.com/AlekseyKanaev/lens/internal/generator"
	"github.com/AlekseyKanaev/lens/internal/loader"
	"github.com/AlekseyKanaev/lens/internal/resolver"
)

func main() {
	os.Exit(run(".", os.Args[1:], os.Stdout, os.Stderr))
}

type mode uint8

const (
	generate mode = iota
	validateOnly
	checkOnly
)

func run(dir string, args []string, out, stderr io.Writer) int {
	// A failed diagnostic write must preserve the original exit status.
	fail := func(code int, problem any) int {
		_, _ = fmt.Fprintln(stderr, "lensgen:", problem)
		return code
	}
	flags := flag.NewFlagSet("lensgen", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		_, _ = fmt.Fprintln(stderr, "Usage: lensgen [-validate | -check] [flags]\n"+
			"Generate projections for the current Go package. Both checking modes are read-only.")
		flags.PrintDefaults()
	}
	validate := flags.Bool("validate", false, "validate root selection, field types and nested projections")
	check := flags.Bool("check", false, "report missing or stale generated code without writing it")
	path := flags.String("config", "", "load this configuration file instead of discovering lens.json")
	types := flags.String("type", "", "comma-separated root types, in addition to //lens:generate directives")
	views := flags.String("views", "", "comma-separated named views, or empty for only the default view")
	strict := flags.Bool("strict", false, "require an explicit decision for each reachable field in each view")
	embedded := flags.String("embedded", "", "embedded field layout (nested or inline)")
	output := flags.String("output", "", "generated Go filename in the current package")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		return fail(2, "unexpected positional arguments, run the command in the target package")
	}

	var overrides config.Overrides
	var explicitConfig bool
	flags.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "config":
			explicitConfig = true
		case "type":
			overrides.Types = splitList(*types)
		case "views":
			overrides.Views = splitList(*views)
		case "strict":
			overrides.Strict = strict
		case "embedded":
			overrides.Embedded = embedded
		case "output":
			overrides.Output = output
		}
	})
	if explicitConfig && *path == "" {
		return fail(2, "-config requires a nonempty path")
	}
	action := generate
	switch {
	case *check && *validate:
		return fail(2, "-check and -validate are mutually exclusive")
	case *check:
		action = checkOnly
	case *validate:
		action = validateOnly
	}

	cfg, err := config.Load(dir, *path, overrides)
	if err != nil {
		return fail(1, err)
	}
	if err := execute(dir, cfg, action, out); err != nil {
		return fail(1, err)
	}
	return 0
}

func execute(dir string, cfg config.Config, action mode, out io.Writer) error {
	input, err := loader.Prepare(dir, cfg)
	if err != nil {
		return err
	}
	if action != validateOnly {
		if err := input.Output.CanReplace(); err != nil {
			return err
		}
	}
	plan, err := resolver.Resolve(input.Package, cfg)
	if err != nil {
		return err
	}
	// Validation includes the names actually used by the emitted code.
	data, err := generator.Generate(plan)
	if err != nil {
		return err
	}
	// A clean source package can still have an invalid generated file.
	// Type-check the pending replacement before publishing or accepting it.
	if action != validateOnly || input.NeedsCheck {
		if err := input.CheckGenerated(data); err != nil {
			return err
		}
	}
	var status string
	switch action {
	case validateOnly:
		names := make([]string, len(input.Package.Roots))
		for i, root := range input.Package.Roots {
			names[i] = root.Obj().Name()
		}
		status = "Validated typed projections for " + strings.Join(names, ", ")
	case checkOnly:
		if err := input.Output.Check(data); err != nil {
			return err
		}
		status = cfg.Output + " is up to date"
	case generate:
		changed, err := input.Output.Write(data)
		if err != nil {
			return err
		}
		if changed {
			status = "Generated " + cfg.Output
		} else {
			status = "Unchanged " + cfg.Output
		}
	}
	_, err = fmt.Fprintln(out, status)
	return err
}

func splitList(s string) *[]string {
	var values []string
	if s != "" {
		values = strings.Split(s, ",")
		for i, value := range values {
			values[i] = strings.TrimSpace(value)
		}
	}
	return &values
}
