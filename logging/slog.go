package logging

import (
	"context"
	"log/slog"
	"slices"
	"strings"

	"github.com/krostar/test"
)

// NewSlogHandler creates a new slog.Handler that forwards logs to a testing instance.
// By default every record is forwarded, whatever its level; use SlogWithLevel to set
// a minimum level.
//
// Each record is logged on a single line, formatted as:
//
//	level=LEVEL attr=value group.attr=value group.subgroup.attr=value message
//
// Attributes are qualified by the groups they belong to (whether they come from WithGroup
// or from group attributes). The time of the record is not displayed.
//
// Log entries are located in this package, not where the logger is called.
func NewSlogHandler(t test.TestingT, opts ...SlogOption) slog.Handler {
	var o slogOptions
	for _, opt := range opts {
		opt(&o)
	}
	return &slogHandler{t: t, level: o.level}
}

// slogHandler is a slog.Handler implementation that forwards all log
// records to a TestingT instance. This allows capturing structured logs emitted
// by the code under test directly in the test output.
//
// The handler supports level filtering, attribute collection, and group nesting.
//
// A handler is never modified once created (WithAttrs and WithGroup return new handlers
// that do not share any mutable state with their parent), hence it is safe for concurrent
// use as long as the underlying TestingT is.
type slogHandler struct {
	t test.TestingT

	level  slog.Leveler
	attrs  []string // attributes provided through WithAttrs, already formatted as key=value
	groups []string // groups opened through WithGroup, qualifying any attribute added from now on
}

// Enabled reports whether the provided level meets or exceeds the handler's configured minimum level.
// Without configured level, every level is enabled.
func (h *slogHandler) Enabled(_ context.Context, level slog.Level) bool {
	if h.level == nil {
		return true
	}

	return level >= h.level.Level()
}

// Handle formats the log record and its attributes, then forwards it to the test log.
//
//nolint:gocritic // record is huge to be passed by copy, but its slog's decision
func (h *slogHandler) Handle(_ context.Context, record slog.Record) error {
	attrs := make([]string, 0, 1+len(h.attrs)+record.NumAttrs())
	attrs = append(attrs, "level="+record.Level.String())
	attrs = append(attrs, h.attrs...)

	for attr := range record.Attrs {
		attrs = h.appendAttr(attrs, nil, attr)
	}

	h.t.Logf("%s %s", strings.Join(attrs, " "), record.Message)

	return nil
}

// WithAttrs creates a new handler with the combined attributes from this handler and the provided attributes.
// Provided attributes are qualified by the groups opened so far.
func (h *slogHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	if len(attrs) == 0 {
		return h
	}

	// clone to never write in a backing array that could be shared with another handler
	formatted := slices.Clone(h.attrs)
	for _, attr := range attrs {
		formatted = h.appendAttr(formatted, nil, attr)
	}

	return &slogHandler{t: h.t, level: h.level, attrs: formatted, groups: h.groups}
}

// WithGroup creates a new handler with the provided group name appended to the existing group path.
// Only attributes added afterward are qualified by the group.
func (h *slogHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}

	// a new slice is allocated to never write in a backing array that could be shared with another handler
	return &slogHandler{t: h.t, level: h.level, attrs: h.attrs, groups: slices.Concat(h.groups, []string{name})}
}

// appendAttr appends the key=value representation of the provided attribute to dst.
// Keys are qualified by the groups opened on the handler, then by `subgroups`: group
// attributes are flattened, each of their attributes being qualified by the group key.
// As required from slog handlers, values are resolved, and empty attributes and groups are ignored.
func (h *slogHandler) appendAttr(dst, subgroups []string, attr slog.Attr) []string {
	attr.Value = attr.Value.Resolve()

	if attr.Equal(slog.Attr{}) {
		return dst
	}

	if attr.Value.Kind() == slog.KindGroup {
		if attr.Key != "" { // groups without key are inlined
			subgroups = slices.Concat(subgroups, []string{attr.Key})
		}

		for _, groupAttr := range attr.Value.Group() {
			dst = h.appendAttr(dst, subgroups, groupAttr)
		}

		return dst
	}

	return append(dst, strings.Join(slices.Concat(h.groups, subgroups, []string{attr.Key}), ".")+"="+attr.Value.String())
}
