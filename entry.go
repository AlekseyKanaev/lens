package lens

// Entry holds one projected map entry. Slices of entries preserve distinct
// inputs even when a transformation produces identical projected keys.
type Entry[K, V any] struct {
	Key   K `json:"key"`
	Value V `json:"value"`
}
