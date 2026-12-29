package logging

import (
	"log/slog"
	"testing"
	"time"

	"github.com/krostar/test/double"
)

func Test_NewSlogHandler(t *testing.T) {
	tests := map[string]struct {
		opts        []SlogOption
		level       slog.Level
		attrs       []slog.Attr
		recordAttrs []slog.Attr
		groups      []string
		enabled     map[slog.Level]bool
		dynamic     *slog.LevelVar
		message     string
		expected    string
	}{
		"simple message": {
			level:    slog.LevelInfo,
			message:  "test message",
			expected: "level=INFO test message",
		},
		"message with attributes": {
			level:    slog.LevelWarn,
			attrs:    []slog.Attr{slog.String("key", "value")},
			message:  "with attributes",
			expected: "level=WARN key=value with attributes",
		},
		"message with group": {
			level:    slog.LevelError,
			groups:   []string{"group1"},
			message:  "with group",
			expected: "level=ERROR with group",
		},
		"message with groups and attributes": {
			level:    slog.LevelInfo,
			groups:   []string{"group1", "group2"},
			attrs:    []slog.Attr{slog.String("key", "value")},
			message:  "complex message",
			expected: "level=INFO group1.group2.key=value complex message",
		},
		"message with record attributes": {
			level:       slog.LevelDebug,
			recordAttrs: []slog.Attr{slog.String("key", "value")},
			message:     "with record attributes",
			expected:    "level=DEBUG key=value with record attributes",
		},
		"non-string attribute values are not mangled": {
			level:       slog.LevelInfo,
			recordAttrs: []slog.Attr{slog.Int("count", 42), slog.Bool("ok", true)},
			message:     "typed attributes",
			expected:    "level=INFO count=42 ok=true typed attributes",
		},
		"default forwards every level": {
			enabled: map[slog.Level]bool{slog.LevelDebug: true, slog.LevelInfo: true, slog.LevelError: true},
		},
		"explicit nil leveler forwards every level": {
			opts:    []SlogOption{SlogWithLevel(nil)},
			enabled: map[slog.Level]bool{slog.LevelDebug: true},
		},
		"custom level filters below the minimum": {
			opts:    []SlogOption{SlogWithLevel(slog.LevelWarn)},
			enabled: map[slog.Level]bool{slog.LevelInfo: false, slog.LevelWarn: true, slog.LevelError: true},
		},
		"dynamic level is re-read on every call": {
			dynamic: new(slog.LevelVar),
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			spiedT := double.NewSpy(double.NewFake())

			if tt.dynamic != nil {
				handler := NewSlogHandler(spiedT, SlogWithLevel(tt.dynamic))

				tt.dynamic.Set(slog.LevelError)

				if handler.Enabled(t.Context(), slog.LevelInfo) {
					t.Error("expected info to be disabled while the dynamic level is error")
				}

				tt.dynamic.Set(slog.LevelInfo)

				if !handler.Enabled(t.Context(), slog.LevelInfo) {
					t.Error("expected info to be enabled after lowering the dynamic level")
				}

				return
			}

			handler := NewSlogHandler(spiedT, tt.opts...)

			for _, group := range tt.groups {
				handler = handler.WithGroup(group)
			}

			if len(tt.attrs) > 0 {
				handler = handler.WithAttrs(tt.attrs)
			}

			if tt.message != "" {
				record := slog.Record{
					Time:    time.Now(),
					Message: tt.message,
					Level:   tt.level,
				}
				record.AddAttrs(tt.recordAttrs...)

				if err := handler.Handle(t.Context(), record); err != nil {
					t.Errorf("unexpected error: %v", err)
				}

				spiedT.ExpectLogsToContain(t, tt.expected)
			}

			for level, want := range tt.enabled {
				if got := handler.Enabled(t.Context(), level); got != want {
					t.Errorf("Enabled(%s) = %v, want %v", level, got, want)
				}
			}
		})
	}
}

func Test_slogHandler_Handle(t *testing.T) {
	t.Run("group attributes are flattened", func(t *testing.T) {
		spiedT := double.NewSpy(double.NewFake())
		handler := NewSlogHandler(spiedT)

		slog.New(handler).Info("msg", slog.Group("g", slog.Int("a", 1), slog.Group("sub", slog.Int("b", 2))), slog.Group("", slog.Int("inlined", 3)))
		spiedT.ExpectLogsToContain(t, "level=INFO g.a=1 g.sub.b=2 inlined=3 msg")
	})

	t.Run("empty attributes and groups are ignored", func(t *testing.T) {
		spiedT := double.NewSpy(double.NewFake())
		handler := NewSlogHandler(spiedT)

		slog.New(handler).Info("msg", slog.Attr{}, slog.Group("empty"))
		spiedT.ExpectLogsToContain(t, "level=INFO msg")
	})

	t.Run("values are resolved", func(t *testing.T) {
		spiedT := double.NewSpy(double.NewFake())
		handler := NewSlogHandler(spiedT)

		slog.New(handler).Info("msg", "secret", resolvedValue("resolved"))
		spiedT.ExpectLogsToContain(t, "level=INFO secret=resolved msg")
	})
}

func Test_slogHandler_WithAttrs(t *testing.T) {
	t.Run("no attributes returns the same handler", func(t *testing.T) {
		handler := NewSlogHandler(double.NewFake())

		if handler.WithAttrs(nil) != handler {
			t.Error("expected no attributes to return the same handler")
		}
	})

	t.Run("handlers do not share state", func(t *testing.T) {
		spiedT := double.NewSpy(double.NewFake())

		// enough attributes for append to have spare capacity, which siblings must not share
		parent := NewSlogHandler(spiedT).WithAttrs([]slog.Attr{slog.Int("x", 1)})
		parent = parent.WithAttrs([]slog.Attr{slog.Int("y", 2)}).WithAttrs([]slog.Attr{slog.Int("z", 3)})

		first := parent.WithAttrs([]slog.Attr{slog.Int("k", 1)})
		second := parent.WithAttrs([]slog.Attr{slog.Int("k", 2)})

		slog.New(first).Info("from first")
		slog.New(second).Info("from second")
		slog.New(parent).Info("from parent")

		spiedT.ExpectLogsToContain(t,
			"level=INFO x=1 y=2 z=3 k=1 from first",
			"level=INFO x=1 y=2 z=3 k=2 from second",
			"level=INFO x=1 y=2 z=3 from parent",
		)
	})
}

func Test_slogHandler_WithGroup(t *testing.T) {
	t.Run("empty name returns the same handler", func(t *testing.T) {
		handler := NewSlogHandler(double.NewFake())

		if handler.WithGroup("") != handler {
			t.Error("expected an empty group name to return the same handler")
		}
	})

	t.Run("only attributes added afterward are qualified", func(t *testing.T) {
		spiedT := double.NewSpy(double.NewFake())
		handler := NewSlogHandler(spiedT)

		slog.New(handler.WithAttrs([]slog.Attr{slog.Int("before", 1)}).WithGroup("g")).Info("msg", "after", 2)
		spiedT.ExpectLogsToContain(t, "level=INFO before=1 g.after=2 msg")
	})

	t.Run("handlers do not share state", func(t *testing.T) {
		spiedT := double.NewSpy(double.NewFake())

		// enough groups for append to have spare capacity, which siblings must not share
		parent := NewSlogHandler(spiedT).WithGroup("a").WithGroup("b").WithGroup("c")

		first := parent.WithGroup("first")
		second := parent.WithGroup("second")

		slog.New(first).Info("from first", "v", 1)
		slog.New(second).Info("from second", "v", 2)
		slog.New(parent).Info("from parent", "v", 0)

		spiedT.ExpectLogsToContain(t,
			"level=INFO a.b.c.first.v=1 from first",
			"level=INFO a.b.c.second.v=2 from second",
			"level=INFO a.b.c.v=0 from parent",
		)
	})
}

type resolvedValue string

func (v resolvedValue) LogValue() slog.Value { return slog.StringValue(string(v)) }
