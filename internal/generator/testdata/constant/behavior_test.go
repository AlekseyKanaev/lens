package fixture

import (
	"encoding/json"
	"testing"
)

func TestByteMapSidesRemainLists(t *testing.T) {
	d := Data{Bytes: []byte{7}, Keys: map[byte]string{7: "private"}, Values: map[string]byte{"private": 8}}
	b, err := json.Marshal(d.Lens())
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(b, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["Bytes"]) != `"Bw=="` || string(fields["Keys"]) != "[7]" || string(fields["Values"]) != "[8]" {
		t.Errorf("unexpected byte encodings in %s", b)
	}
}

func TestConstantMask(t *testing.T) {
	d := &Data{Rows: map[string][]byte{"key": nil}, Untrusted: []any{"private", nil}, Tags: []string{"", "value"}}
	v := d.Lens()
	if v.Hash != "***" || v.Payload != "***" || v.Rows[0] != "***" || v.Untrusted[0] != "[REDACTED]" || v.Untrusted[1] != nil || v.Tags[0] != "[REDACTED]" || v.Tags[1] != "***" {
		t.Errorf("wrong masks: %+v", v)
	}
}
