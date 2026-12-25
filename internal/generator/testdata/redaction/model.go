package fixture

import "errors"

type Event struct {
	Secret  string  `lens:"redact"`
	Masked  string  `lens:"mask"`
	Literal string  `lens:"show"`
	Hook    func()  `lens:"show"`
	Email   string  `lens:"mask=email"`
	Bytes   []byte  `lens:"text"`
	Failed  string  `lens:"@format|mask"`
	Panic   string  `lens:"@format"`
	Dynamic any     `lens:"show"`
	Score   float64 `lens:"show"`
}

func format(value string) (string, error) {
	if value == "panic" {
		panic("private")
	}
	return value, errors.New("private")
}

type Label string

//lens:generate
type Counts struct {
	Labels map[Label]int `lens:"map[show]show"`
}
