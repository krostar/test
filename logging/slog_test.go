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
			expected: "group1.level=ERROR with group",
		},
		"message with groups and attributes": {
			level:    slog.LevelInfo,
			groups:   []string{"group1", "group2"},
			attrs:    []slog.Attr{slog.String("key", "value")},
			message:  "complex message",
			expected: "group1.group2.level=INFO group1.group2.key=value complex message",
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
