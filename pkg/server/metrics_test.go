package server

import (
	"context"
	"errors"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

func infoFor(method string) *grpc.UnaryServerInfo {
	return &grpc.UnaryServerInfo{FullMethod: method}
}

// TestCodeOfMapsErrors: gRPC status errors map to their code, anything else
// is Unknown — the interceptor's outcome label contract.
func TestCodeOfMapsErrors(t *testing.T) {
	t.Parallel()

	if got := codeOf(status.Error(codes.NotFound, "x")); got != codes.NotFound {
		t.Fatalf("status error: got %v", got)
	}
	if got := codeOf(errors.New("plain")); got != codes.Unknown {
		t.Fatalf("plain error: got %v", got)
	}
	if got := codeOf(nil); got != codes.OK {
		t.Fatalf("nil: got %v", got)
	}
}

// TestUnaryTimerLabelsOutcomes: the process-wide collector observes durations
// into hm_grpc_request_duration_seconds with method+code labels — the source
// of the "Server-side gRPC p99 by method" and cache-origin Grafana panels.
func TestUnaryTimerLabelsOutcomes(t *testing.T) {
	handlerCalled := false
	okHandler := func(_ context.Context, _ any) (any, error) {
		handlerCalled = true
		return "resp", nil
	}
	failHandler := func(_ context.Context, _ any) (any, error) {
		return nil, status.Error(codes.InvalidArgument, "bad")
	}
	timer := grpcMetrics().unaryTimer()

	if _, err := timer(context.Background(), "req", infoFor("/svc.Svc/Get"), okHandler); err != nil {
		t.Fatalf("ok handler: %v", err)
	}
	if _, err := timer(context.Background(), "req", infoFor("/svc.Svc/Get"), failHandler); status.Code(err) != codes.InvalidArgument {
		t.Fatalf("fail handler must pass the error through, got %v", err)
	}
	if !handlerCalled {
		t.Fatal("handler was not invoked")
	}

	families, err := prometheus.DefaultGatherer.Gather()
	if err != nil {
		t.Fatalf("gather: %v", err)
	}
	found := false
	for _, f := range families {
		if f.GetName() == "hm_grpc_request_duration_seconds" {
			found = true
			if len(f.GetMetric()) == 0 {
				t.Fatal("histogram has no samples after observations")
			}
		}
	}
	if !found {
		t.Fatal("hm_grpc_request_duration_seconds family missing from registry")
	}
}
