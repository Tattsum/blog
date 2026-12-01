package rpc_test

import (
	"math"
	"testing"

	"github.com/Tattsum/blog/backend/internal/interface/rpc"
)

func TestTotalCountToProto(t *testing.T) {
	tests := []struct {
		name string
		in   int64
		want int32
	}{
		{"zero", 0, 0},
		{"within range", 42, 42},
		{"int32 max is kept", math.MaxInt32, math.MaxInt32},
		{"overflow is clamped to int32 max", math.MaxInt32 + 1, math.MaxInt32},
		{"negative is clamped to zero", -1, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := rpc.TotalCountToProto(tt.in); got != tt.want {
				t.Errorf("TotalCountToProto(%d) = %d, want %d", tt.in, got, tt.want)
			}
		})
	}
}
