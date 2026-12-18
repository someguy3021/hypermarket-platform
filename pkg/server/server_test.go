package server

// Unit tests for the shared service template: the health/readiness probe
// surface, the panic-recovering interceptor and the access-log levels.

import (
	"context"
	"errors"
	"log/slog"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func TestReadinessHandlerAggregatesChecks(t *testing.T) {
	ok := CheckFunc{ProbeName: "db", Fn: func(context.Context) error { return nil }}
	fail := CheckFunc{ProbeName: "kafka", Fn: func(context.Context) error { return errors.New("leader lost") }}

	handler := readinessHandler([]HealthChecker{ok})
	rec := httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("all-passing checks: status %d body %q", rec.Code, rec.Body.String())
	}

	handler = readinessHandler([]HealthChecker{ok, fail})
	rec = httptest.NewRecorder()
	handler(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("failing check: status %d", rec.Code)
	}
	if body := rec.Body.String(); body == "" || !contains(body, "kafka") {
		t.Fatalf("failure body must name the probe: %q", body)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func TestRecoveryUnaryTurnsPanicsIntoInternal(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ic := recoveryUnary(log)

	handler := func(_ context.Context, _ any) (any, error) {
		panic("boom")
	}
	_, err := ic(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/Boom"}, handler)
	if err == nil {
		t.Fatal("panic must surface as an error")
	}
	if status.Code(err) != codes.Internal {
		t.Fatalf("panic must map to Internal, got %v", status.Code(err))
	}

	// A calm handler passes straight through.
	resp, err := ic(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/Calm"},
		func(_ context.Context, _ any) (any, error) { return "ok", nil })
	if err != nil || resp != "ok" {
		t.Fatalf("calm handler: resp=%v err=%v", resp, err)
	}
}

func TestAccessLogUnaryPassesThrough(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ic := accessLogUnary(log)

	wantErr := status.Error(codes.NotFound, "missing")
	resp, err := ic(context.Background(), nil, &grpc.UnaryServerInfo{FullMethod: "/svc/Get"},
		func(_ context.Context, _ any) (any, error) { return "x", wantErr })
	if err == nil || resp != "x" {
		t.Fatalf("the interceptor must not swallow handler results: resp=%v err=%v", resp, err)
	}
}

type oneShotStream struct {
	grpc.ServerStream
	msgs int
}

func (s *oneShotStream) RecvMsg(any) error {
	s.msgs++
	if s.msgs == 1 {
		panic("stream boom")
	}
	return nil
}

func TestRecoveryStreamCoversStreamingHandlers(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	ic := recoveryStream(log)

	err := ic(nil, &oneShotStream{}, &grpc.StreamServerInfo{FullMethod: "/svc/Stream"},
		func(_ any, ss grpc.ServerStream) error { return ss.RecvMsg(nil) })
	if status.Code(err) != codes.Internal {
		t.Fatalf("stream panic must map to Internal, got %v", err)
	}
}
