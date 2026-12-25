package fixtures

import "time"

// Submission exposes lengths and presence flags without copying the inputs.
type Submission struct {
	Title   string        `lens:"len,name=title_length"`
	Payload []byte        `lens:"len,name=payload_bytes"`
	Tags    []string      `lens:"present,name=tags_set"`
	Consent *bool         `lens:"present,name=consent_set"`
	Note    *string       `lens:"present,name=note_set,omitempty"`
	Token   string        `lens:"mask,name=token,omitempty"`
	Latency time.Duration `lens:"format=ms,name=latency_ms,omitempty"`
}
