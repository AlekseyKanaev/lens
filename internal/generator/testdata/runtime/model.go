package fixture

import (
	"errors"
	"strings"
	"time"
	"unsafe"
)

// Exercise collisions between generated locals, imports and application code.
func src(s string) string { return strings.TrimSpace(s) }
func lens(s string, n int, keep bool, labels ...string) (string, error) {
	if n != 10 || !keep || strings.Join(labels, "-") != "X,Y-001" {
		panic("argument binding")
	}
	switch s {
	case "bad":
		return "SECRET PARTIAL", errors.New("SECRET ERROR")
	case "panic":
		panic("SECRET PANIC")
	case "nil":
		panic(nil)
	}
	return strings.ToUpper(s), nil
}

var calls int

func step(s string) string {
	calls++
	return s
}

type Label string

func (Label) MarshalJSON() ([]byte, error) { panic("source method") }
func (Label) String() string               { panic("source method") }

type Record struct {
	Email  Label  `lens-all:"mask=email"`
	Secret string `lens-all:"-"`
}
type Box[T any] struct {
	Item T `lens-all:"show"`
}

//lens:generate
type Event struct {
	Invisible  string
	Names      []string          `lens:"[]@src|@lens=010,true,\"X,Y\",001|@step|mask=1"`
	Optional   string            `lens:"@step|mask,omitempty"`
	Text       [][]byte          `lens:"[]text|mask=0,1"`
	Original   []byte            `lens:"show"`
	Safe       [3]byte           `lens:"hex|mask=0,2"`
	Encoded    []byte            `lens:"base64"`
	Never      []byte            `lens:"mask"`
	Codepoints Label             `lens:"len"`
	Lapsed     time.Duration     `lens:"format=ms,name=ms,omitempty"`
	Created    time.Time         `lens:"format=rfc3339"`
	Flags      []*bool           `lens:"[]present"`
	Empty      []Label           `lens:"present"`
	Absent     []Label           `lens:"present,omitempty"`
	Child      *Record           `lens-all:"show"`
	List       [2][]*Record      `lens-all:"show"`
	Indexed    map[Label][]Label `lens:"map[show]show"`
	ByMail     map[string]string `lens:"map[mask=email]@lens=10,true,\"X,Y\",001"`
	Keys       map[string]int    `lens:"map[mask=1]-"`
	Values     map[string]Record `lens:"map[-]show"`
	Hide       map[string]string `lens:"map[mask]redact"`
	Dynamic    []any             `lens-all:"show"`
	Literal    struct {
		Value int `lens:"show"`
	} `lens:"show"`
	Generic  Box[Label]     `lens:"show"`
	Hook     func()         `lens:"show"`
	Pipe     chan string    `lens:"show"`
	Pointer  unsafe.Pointer `lens:"show"`
	Full     string         `lens:"redact"`
	Approval *bool          `lens:"present"`
	Number   *int           `lens:"show"`
	Account  string         `lens-all:"show" lens-audit:"@lens=10,true,\"X,Y\",001"`
}

//lens:generate
type Encodings struct {
	Encoded [3]byte    `lens:"hex|@first"`
	Bytes   [3]byte    `lens:"base64|@first"`
	Title   [3]byte    `lens:"text|@first"`
	Labels  [][]string `lens:"[][]@first"`
}

func first(values ...string) string {
	if values[0] == "" {
		panic("bad")
	}
	return values[0]
}
