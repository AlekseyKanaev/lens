// Package lens provides masks and shared types for generated Go projections.
//
// The lensgen command reads struct tags at generation time. Attach a
// //lens:generate directive to a type or select it with the -type flag.
// The default projection includes fields selected with lens or lens-all.
// A named view uses its own rules and the shared lens-all rules.
//
// A generated view can be reused across multiple outputs. For example,
// log and encode a Request with the two default consumers.
//
//	view := req.Lens()
//	slog.Info("received", view.Slog())
//	data, err := view.JSON()
//
// The view also implements json.Marshaler and, by default, slog.LogValuer.
// Include "zap" in the consumers list in lens.json to generate view.Zap().
//
// The original struct keeps its existing logging and serialization behavior.
// Review each view and its custom formatters for the intended destination.
package lens
