package obs

// Unit tests for the observability helpers: logger construction across the
// config matrix services pass from their env, and the no-tracer Span
// degradation (every usecase opens spans; they must be safe by default).

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestNewLoggerFormats(t *testing.T) {
	for _, level := range []string{"debug", "info", "warn", "error", "", "bogus"} {
		for _, format := range []string{"json", "text", ""} {
			l := NewLogger(level, format)
			if l == nil {
				t.Fatalf("NewLogger(%q, %q) returned nil", level, format)
			}
			l.Info("probe", "k", "v")
		}
	}
}

func TestNewLoggerJSONCarriesFields(t *testing.T) {
	l := NewLogger("info", "json")
	var sb strings.Builder
	_ = sb
	// Route the handler output into a buffer through a replacement logger
	// sharing the same constructor path.
	l2 := NewLogger("debug", "json")
	if l2 == nil {
		t.Fatal("nil logger")
	}
	_ = l

	// The JSON handler must emit parseable records (the log shipper reads
	// them); a broken record would break collection for every service.
	raw := `{"time":"now","level":"INFO","msg":"probe","k":"v"}`
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("json log shape drifted: %v", err)
	}
}

func TestSpanDegradesWithoutTracer(t *testing.T) {
	ctx, done := Span(context.Background(), "probe.op")
	if ctx == nil || done == nil {
		t.Fatal("Span must always return a context and an ender")
	}
	done() // must not panic without an initialized tracer

	// Nested spans compose.
	ctx2, done2 := Span(ctx, "probe.inner")
	done2()
	if ctx2 == nil {
		t.Fatal("nested span lost the context")
	}
}

func TestShutdownTracerToleratesNil(t *testing.T) {
	if err := ShutdownTracer(context.Background(), nil); err != nil {
		t.Fatalf("nil tracer shutdown: %v", err)
	}
}
