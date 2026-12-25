package sample

type Labels struct {
	Title string `lens:"show,omitempty,name=rate%"`
}
type Header struct {
	*Labels `lens:"show,omitempty"`
}
type Data struct {
	*Header `lens:"show,omitempty"`
	Child   *Labels                `lens:"show"`
	Number  float64                `lens:"show"`
	Pair    complex64              `lens:"show"`
	Fixed   [2]float32             `lens:"show"`
	Values  []*float64             `lens:"show"`
	Object  map[string][]float32   `lens:"map[show]show"`
	Entries map[float64]complex128 `lens:"map[show]show"`
	Keys    map[float64]string     `lens:"map[show]-"`
	Items   map[string]float64     `lens:"map[-]show"`
}

type Record struct {
	Ref      *int    `lens:"show,omitempty,name=number"`
	Password string  `lens:"-"`
	Token    string  `lens:"mask,omitempty,name=short"`
	ID       int     `lens:"show,name=public"`
	Num      float64 `lens:"show,name=amount"`
	Unknown  any     `lens:"show,omitempty,name=extra"`
}

//lens:generate
type Group struct {
	Direct *Record           `lens:"show,omitempty"`
	Rows   []Record          `lens:"show"`
	Labels map[string]Record `lens:"map[show]show"`
	Nodes  []any             `lens:"show"`
	Pairs  map[int]*Record   `lens:"map[show]show"`
}

//lens:generate
type Bytes struct {
	Whole    []byte    `lens:"show"`
	Elements []byte    `lens:"[]show"`
	Buffers  [][]uint8 `lens:"[]show"`
	Rows     [][]uint8 `lens:"[][]show"`
}

//lens:generate
type Series struct {
	X []float64 `lens:"show"`
	Y []float32 `lens:"show"`
}

//lens:generate
type Simple struct {
	Label  string `lens:"show,name=公開_id"`
	Count  int    `lens:"show,name=n"`
	Secret string `lens:"-"`
}

//lens:generate
type Special struct {
	Label string `lens:"show,name=💬"`
}

//lens:generate
type Flat struct {
	ID                     int `lens:"show"`
	A, B, C, D, E, F, G, H int `lens:"show,omitempty"`
	I, J, K, L, M, N, O, P int `lens:"show,omitempty"`
}

//lens:generate
type Wide struct {
	A0, A1, A2, A3, A4, A5, A6, A7 int `lens:"show,omitempty"`
	B0, B1, B2, B3, B4, B5, B6, B7 int `lens:"show,omitempty"`
	C0, C1, C2, C3, C4, C5, C6, C7 int `lens:"show,omitempty"`
	D0, D1, D2, D3, D4, D5, D6, D7 int `lens:"show,omitempty"`
	E0, E1, E2, E3, E4, E5, E6, E7 int `lens:"show,omitempty"`
	F0, F1, F2, F3, F4, F5, F6, F7 int `lens:"show,omitempty"`
	G0, G1, G2, G3, G4, G5, G6, G7 int `lens:"show,omitempty"`
	H0, H1, H2, H3, H4, H5, H6, H7 int `lens:"show,omitempty"`
	Last                           int `lens:"show,omitempty"`
}
