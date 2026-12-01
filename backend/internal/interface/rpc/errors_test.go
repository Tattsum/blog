package rpc_test

import (
	"errors"
	"testing"

	"connectrpc.com/connect"

	"github.com/Tattsum/blog/backend/internal/interface/rpc"
)

func TestMapHandlerError_nil(t *testing.T) {
	if rpc.MapHandlerError(nil) != nil {
		t.Fatal("expected nil")
	}
}

func TestMapHandlerError_passThroughConnectError(t *testing.T) {
	orig := connect.NewError(connect.CodeInvalidArgument, errors.New("bad input"))
	out := rpc.MapHandlerError(orig)
	if !errors.Is(out, orig) {
		t.Fatal("expected same connect error instance")
	}
}

func TestMapHandlerError_wrapsPlainError(t *testing.T) {
	plain := errors.New("sql: connection refused secret details")
	out := rpc.MapHandlerError(plain)
	if out == nil {
		t.Fatal("expected error")
	}
	var ce *connect.Error
	if !errors.As(out, &ce) {
		t.Fatalf("expected *connect.Error, got %T", out)
	}
	if ce.Code() != connect.CodeInternal {
		t.Fatalf("code: got %v want %v", ce.Code(), connect.CodeInternal)
	}
	if ce.Message() == plain.Error() {
		t.Fatal("must not expose underlying error message")
	}
}

func TestMapHandlerError_vertexPublisherModelNoAccess(t *testing.T) {
	plain := errors.New(`Publisher Model foo does not have access`)
	out := rpc.MapHandlerError(plain)
	if out == nil {
		t.Fatal("expected error")
	}
	var ce *connect.Error
	if !errors.As(out, &ce) {
		t.Fatalf("expected *connect.Error, got %T", out)
	}
	if ce.Code() != connect.CodeFailedPrecondition {
		t.Fatalf("code: got %v want %v", ce.Code(), connect.CodeFailedPrecondition)
	}
}
