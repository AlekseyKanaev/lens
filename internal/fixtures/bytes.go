package fixtures

// ByteFields uses a whole-buffer conversion before each partial mask.
type ByteFields struct {
	Payload []byte   `lens:"len,name=payload_bytes"`
	Chunks  [][]byte `lens:"[]len,name=chunk_bytes"`
	Secret  []byte   `lens:"mask,name=secret"`
	Label   []byte   `lens:"text|mask=0,1,name=label,omitempty"`
	Digest  [6]byte  `lens:"hex|mask=4,name=digest"`
	Proof   []uint8  `lens:"base64|mask=2,name=proof"`
	Tokens  [][]byte `lens:"[]text|@trim|mask=0,4,name=tokens"`
}

// PublicBytes illustrates standalone conversions. They expose all contents.
type PublicBytes struct {
	Label []byte  `lens:"text"`
	Color [3]byte `lens:"hex"`
	Data  []byte  `lens:"base64"`
}
