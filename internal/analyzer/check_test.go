package analyzer

import (
	"go/ast"
	"go/constant"
	goparser "go/parser"
	"go/token"
	"go/types"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/AlekseyKanaev/lens/internal/parser"
)

// Type-check a self-contained source package. No functions are executed,
// and tests need neither a filesystem importer nor installed export data.
func fixture(t *testing.T, path, source string) *types.Package {
	t.Helper()
	files := token.NewFileSet()
	f, err := goparser.ParseFile(files, "model.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	pkg, err := (&types.Config{}).Check(path, files, []*ast.File{f}, nil)
	if err != nil {
		t.Fatal(err)
	}
	return pkg
}

func steps(t *testing.T, tag string) []parser.Step {
	t.Helper()
	r, err := parser.Parse(tag)
	if err != nil {
		t.Fatalf("parse %q: %v", tag, err)
	}
	return r.Expr.Steps
}

func TestBuiltins(t *testing.T) {
	pkg := fixture(t, "models", `package models
	type Label string
	type Octet = uint8
	type Buffer []Octet
	type Digest [16]byte
	type Bytes = Buffer
	type OtherByte uint8
	type OtherBuffer []OtherByte
	type Count int32
	type List []int
	type Scores map[string]int
	type Pair [2]bool
	type Callback func()
	type Stream chan int
	type Model struct{}
	type Ref *Model
	type Unknown any
	type Complex complex128
	type Time struct{}
	type Duration int64
	`)
	for _, tc := range []struct {
		in, tag  string
		out      types.BasicKind
		fallible bool
	}{
		{"Label", "mask", types.String, false},
		{"Label", "mask=6,4", types.String, false},
		{"Label", "mask=email", types.String, true},
		{"Label", "len", types.Int, false},
		{"Buffer", "mask", types.String, false},
		{"Buffer", "text", types.String, true},
		{"Digest", "base64", types.String, false},
		{"Digest", "hex", types.String, false},
		{"Bytes", "text", types.String, true},
		{"Scores", "len", types.Int, false},
		{"Pair", "len", types.Int, false},
		{"List", "len", types.Int, false},
		{"List", "present", types.Bool, false},
		{"Scores", "present", types.Bool, false},
		{"Count", "present", types.Bool, false},
		{"Label", "present", types.Bool, false},
		{"Complex", "present", types.Bool, false},
		{"Ref", "present", types.Bool, false},
		{"Unknown", "redact", types.String, false},
		{"Callback", "redact", types.String, false},
		{"Model", "redact", types.String, false},
	} {
		in := pkg.Scope().Lookup(tc.in).Type()
		got, err := Check(pkg, types.SizesFor("gc", "amd64"), in, steps(t, tc.tag))
		if err != nil || len(got) != 1 || got[0].Input != in || got[0].Output != types.Typ[tc.out] ||
			got[0].Fallible != tc.fallible || got.CanFail() != tc.fallible || got[0].Function != nil {
			t.Errorf("%s %s: got %+v, %v", tc.in, tc.tag, got, err)
		}
	}
	for _, tc := range []struct{ in, tag string }{
		{"Count", "mask"}, {"List", "mask"}, {"Buffer", "mask=1"}, {"Digest", "mask=0,4"},
		{"Bytes", "mask=email"}, {"OtherBuffer", "text"}, {"List", "hex"}, {"Label", "base64"},
		{"Ref", "len"}, {"Count", "len"}, {"Stream", "len"}, {"Model", "present"},
		{"Unknown", "present"}, {"Pair", "present"}, {"Stream", "present"}, {"Callback", "present"},
		{"Duration", "format=ms"}, {"Time", "format=rfc3339"},
	} {
		in := pkg.Scope().Lookup(tc.in).Type()
		ops := steps(t, tc.tag)
		got, err := Check(pkg, types.SizesFor("gc", "amd64"), in, ops)
		if got != nil || err == nil || !strings.Contains(err.Error(), string(ops[0].Action)) {
			t.Errorf("%s %s: got %+v, %v, want action diagnostic", tc.in, tc.tag, got, err)
		}
	}
}

func TestTimeTypes(t *testing.T) {
	pkg := fixture(t, "time", `package time
	type Time struct{}
	type Stamp = Time
	type Duration int64
	type Interval = Duration
	type Other Duration
	`)
	for _, tc := range []struct {
		in, tag string
		want    types.BasicKind
	}{
		{"Time", "format=rfc3339", types.String},
		{"Stamp", "format=rfc3339", types.String},
		{"Duration", "format=ms", types.Int64},
		{"Interval", "format=ms", types.Int64},
		{"Other", "format=ms", types.Invalid},
		{"Time", "format=ms", types.Invalid},
		{"Duration", "format=rfc3339", types.Invalid},
	} {
		got, err := Check(pkg, types.SizesFor("gc", "amd64"), pkg.Scope().Lookup(tc.in).Type(), steps(t, tc.tag))
		if tc.want == types.Invalid {
			if err == nil {
				t.Errorf("accepted %s for %s", tc.in, tc.tag)
			}
		} else if err != nil || len(got) != 1 || got[0].Output != types.Typ[tc.want] || got[0].Fallible {
			t.Errorf("%s %s: got %+v, %v", tc.in, tc.tag, got, err)
		}
	}
}

func TestCustomChain(t *testing.T) {
	pkg := fixture(t, "model", `package model
	type Unit string
	type Digits uint8
	type Switch bool
	type Text = string
	type Err = error
	func prepare(s Text, unit Unit, places Digits, active Switch) (Text, Err) { panic("not called") }
	func decorate(s string, words ...string) string { panic("not called") }
	`)
	var in types.Type = types.NewSlice(types.Typ[types.Byte])
	ops := steps(t, `text|@prepare=KiB,010,true|@decorate="a,b|c",001,false|mask=0,4`)
	got, err := Check(pkg, types.SizesFor("gc", "amd64"), in, ops)
	if err != nil || len(got) != 4 {
		t.Fatalf("got %+v, %v", got, err)
	}
	for i, op := range got {
		if op.Input != in || op.Output != types.Typ[types.String] || op.Fallible != (i < 2) ||
			op.Offset != ops[i].Offset || op.Action != ops[i].Action {
			t.Errorf("step %d: %+v", i, op)
		}
		in = op.Output
	}
	if got[1].Function != pkg.Scope().Lookup("prepare") || got[2].Function != pkg.Scope().Lookup("decorate") {
		t.Fatalf("functions not resolved: %+v", got)
	}
	if !slices.Equal(spellings(got[1].Args), []string{`"KiB"`, "10", "true"}) ||
		!slices.Equal(spellings(got[2].Args), []string{`"a,b|c"`, `"001"`, `"false"`}) ||
		got[3].Suffix != 4 {
		t.Fatalf("unexpected constants or mask: %+v", got)
	}
}

func spellings(values []constant.Value) []string {
	var result []string
	for _, v := range values {
		result = append(result, v.ExactString())
	}
	return result
}

func TestCustomFunctionTypes(t *testing.T) {
	pkg := fixture(t, "model", `package model
	type Label string
	type Text = string
	type Person struct{}
	func (*Person) Name() string { return "" }
	type Namer interface{ Name() string }
	type Problem struct{}
	func (Problem) Error() string { return "" }
	var fn func(string) string
	func generic[T any](T) string { return "" }
	func noInput() string { return "" }
	func none(string) {}
	func named(string) Label { return "" }
	func wrong(string) (string,Problem) { return "", Problem{} }
	func extra(string) (string,int,error) { return "",0,nil }
	func fromString(string) string { return "" }
	func fromLabel(Label) string { return "" }
	func fromName(Namer) string { return "" }
	func fromAny(any) string { return "" }
	func fromSlice([]int) string { return "" }
	func plain(string, bool) string { return "" }
	func variadic(string, int8, ...bool) string { return "" }
	func all(...string) string { return "" }
	func ambiguous(string, any) string { return "" }
	func float(string,float64) string { return "" }
	`)
	str := types.Typ[types.String]
	alias := pkg.Scope().Lookup("Text").Type()
	label := pkg.Scope().Lookup("Label").Type()
	person := pkg.Scope().Lookup("Person").Type()
	for _, tc := range []struct {
		in  types.Type
		tag string
	}{
		{str, "@fromString"}, {alias, "@fromString"}, {label, "@fromLabel"},
		{types.NewPointer(person), "@fromName"}, {person, "@fromAny"},
		{types.NewSlice(types.Typ[types.Int]), "@fromSlice"},
		{str, "@plain=false"}, {str, "@variadic=-8"}, {str, "@variadic=+1,true,false"},
		{str, "@all"}, {str, "@all=alpha,beta"},
	} {
		chain, err := Check(pkg, types.SizesFor("gc", "amd64"), tc.in, steps(t, tc.tag))
		if err != nil || len(chain) != 1 || !chain.CanFail() || !types.AssignableTo(tc.in, chain[0].Parameter) {
			t.Errorf("%s: incorrect custom binding %+v, %v", tc.tag, chain, err)
		}
	}
	for _, tc := range []struct {
		in          types.Type
		tag, reason string
	}{
		{str, "@missing", "same package"}, {str, "@fn", "same package"}, {str, "@len", "same package"},
		{str, "@generic", "generic"}, {str, "@noInput", "input parameter"},
		{str, "@none", "return"}, {str, "@named", "return"}, {str, "@wrong", "return"}, {str, "@extra", "return"},
		{str, "@plain", "arguments"}, {str, "@plain=true,privateLiteral", "arguments"},
		{str, "@plain=privateLiteral", "argument 1"}, {str, `@plain="true"`, "quoted"},
		{str, "@variadic", "arguments"}, {str, "@variadic=2,true,privateLiteral", "argument 3"},
		{str, "@fromLabel", "assignable"}, {label, "@fromString", "assignable"}, {person, "@fromName", "assignable"},
		{str, "@fromString|@fromLabel", "assignable"}, {str, "@float=4", "integer"}, {str, "@ambiguous=privateLiteral", "concrete"},
	} {
		ops := steps(t, tc.tag)
		got, err := Check(pkg, types.SizesFor("gc", "amd64"), tc.in, ops)
		if got != nil || err == nil || !strings.Contains(err.Error(), "@"+ops[len(ops)-1].Function) ||
			!strings.Contains(err.Error(), tc.reason) || strings.Contains(err.Error(), "privateLiteral") {
			t.Errorf("%s: got %+v, %v, want safe %q diagnostic", tc.tag, got, err, tc.reason)
		}
	}
}

func TestNumericBounds(t *testing.T) {
	pkg := fixture(t, "model", `package model
	func small(string,int8) string { return "" }
	func byteArg(string,byte) string { return "" }
	func machine(string,int) string { return "" }
	func width(string,uintptr) string { return "" }
	func huge(string,uint64) string { return "" }
	func signed(string,int64) string { return "" }
	`)
	for _, tc := range []struct {
		tag, arch, want string
	}{
		{"@small=-128", "386", "-128"}, {"@small=-129", "386", ""},
		{"@small=+127", "386", "127"}, {"@small=128", "386", ""},
		{"@byteArg=+255", "amd64", "255"}, {"@byteArg=-1", "amd64", ""},
		{"@byteArg=256", "amd64", ""}, {"@byteArg=00089", "amd64", "89"},
		{"@machine=2147483648", "386", ""}, {"@machine=2147483648", "amd64", "2147483648"},
		{"@width=4294967295", "386", "4294967295"}, {"@width=4294967296", "386", ""},
		{"@huge=18446744073709551615", "386", "18446744073709551615"},
		{"@huge=18446744073709551616", "amd64", ""},
		{"@signed=-9223372036854775808", "386", "-9223372036854775808"},
		{"@signed=9223372036854775808", "amd64", ""},
		{"@machine=privateLiteral", "amd64", ""}, {`@small="123"`, "386", ""},
	} {
		ops := steps(t, tc.tag)
		got, err := Check(pkg, types.SizesFor("gc", tc.arch), types.Typ[types.String], ops)
		if tc.want == "" {
			if err == nil || strings.Contains(err.Error(), ops[0].Args[0].Value) {
				t.Errorf("%s on %s: expected safe error, got %v", tc.tag, tc.arch, err)
			}
		} else if err != nil || got[0].Args[0].ExactString() != tc.want {
			t.Errorf("%s on %s: got %+v, %v", tc.tag, tc.arch, got, err)
		}
	}
}

func TestMaskCounts(t *testing.T) {
	for _, tc := range []struct {
		tag string
		ok  bool
	}{
		{"mask=2147483647,0", true}, {"mask=2147483648,0", false}, {"mask=0,2147483648", false},
	} {
		if !tc.ok && strconv.IntSize == 32 {
			continue
		} // rejected earlier by the parser
		_, err := Check(nil, types.SizesFor("gc", "386"), types.Typ[types.String], steps(t, tc.tag))
		if (err == nil) != tc.ok {
			t.Errorf("%s on 386: %v", tc.tag, err)
		}
	}
}
