package logging

import (
	"log/slog"
)

// SlogOption configures a slog handler created by NewSlogHandler.
// It follows the functional options pattern.
type SlogOption func(o *slogOptions)

// SlogWithLevel sets the minimum level a record must have to be forwarded to the
// test log. Records below this level are dropped by Enabled.
// A slog.Leveler is accepted so a dynamic level (e.g. *slog.LevelVar) can be provided.
// By default (or when level is nil) there is no minimum level: every record is forwarded.
func SlogWithLevel(level slog.Leveler) SlogOption {
	return func(o *slogOptions) { o.level = level }
}

type slogOptions struct {
	level slog.Leveler
}
