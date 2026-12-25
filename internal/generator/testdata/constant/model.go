package fixture

//lens:generate
type Data struct {
	Hash      [8]byte           `lens:"hex|mask"`
	Payload   []byte            `lens:"base64|mask"`
	Rows      map[string][]byte `lens:"map[-]base64|mask"`
	Count     int               `lens:"show"`
	Untrusted []any             `lens:"show"`
	Tags      []string          `lens:"[]@check|mask"`
	Bytes     []byte            `lens:"show"`
	Keys      map[byte]string   `lens:"map[show]-"`
	Values    map[string]byte   `lens:"map[-]show"`
}

func check(value string) string {
	if value == "" {
		panic("bad")
	}
	return value
}
