package config

import (
	"testing"
	"time"
)

// TestMustParseDefaults: a clean environment yields the documented defaults —
// services rely on these (log level, shutdown window, reflection off).
func TestMustParseDefaults(t *testing.T) {
	t.Setenv("SERVICE_NAME", "")
	t.Setenv("LOG_LEVEL", "")
	t.Setenv("OTEL_EXPORTER_OTLP_ENDPOINT", "")

	cfg := MustParse[Base]()
	if cfg.ServiceName != "hm-service" {
		t.Fatalf("ServiceName: %q", cfg.ServiceName)
	}
	if cfg.LogLevel != "info" {
		t.Fatalf("LogLevel: %q", cfg.LogLevel)
	}
	if cfg.ServiceVersion != "dev" {
		t.Fatalf("ServiceVersion: %q", cfg.ServiceVersion)
	}
	if cfg.ShutdownTimeout != 10*time.Second {
		t.Fatalf("ShutdownTimeout: %v", cfg.ShutdownTimeout)
	}
	if cfg.GRPCReflection {
		t.Fatal("GRPCReflection must default to false")
	}
	if cfg.OtelSampleRatio != 1 {
		t.Fatalf("OtelSampleRatio: %v", cfg.OtelSampleRatio)
	}
}

// TestMustParseReadsEnv: explicit env values override defaults — the boot
// contract every service's compose env depends on.
func TestMustParseReadsEnv(t *testing.T) {
	t.Setenv("SERVICE_NAME", "hm-test")
	t.Setenv("LOG_LEVEL", "debug")
	t.Setenv("SHUTDOWN_TIMEOUT", "3s")
	t.Setenv("GRPC_REFLECTION", "true")

	cfg := MustParse[Base]()
	if cfg.ServiceName != "hm-test" || cfg.LogLevel != "debug" {
		t.Fatalf("env not read: %+v", cfg)
	}
	if cfg.ShutdownTimeout != 3*time.Second {
		t.Fatalf("ShutdownTimeout: %v", cfg.ShutdownTimeout)
	}
	if !cfg.GRPCReflection {
		t.Fatal("GRPCReflection=true must be read from env")
	}
}
