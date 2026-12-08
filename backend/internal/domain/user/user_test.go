package user_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/Tattsum/blog/backend/internal/domain/user"
)

func TestValidateNewPassword(t *testing.T) {
	tests := []struct {
		name     string
		password string
		wantErr  error
	}{
		{name: "14 code points is too short", password: strings.Repeat("a", 14), wantErr: user.ErrPasswordTooShort},
		{name: "15 code points is accepted", password: strings.Repeat("a", 15)},
		{name: "15 full-width characters (45 bytes) are accepted", password: strings.Repeat("あ", 15)},
		{name: "72 bytes are accepted", password: strings.Repeat("a", 72)},
		{name: "73 bytes are rejected", password: strings.Repeat("a", 73), wantErr: user.ErrPasswordTooLong},
		{name: "25 full-width characters (75 bytes) are rejected", password: strings.Repeat("あ", 25), wantErr: user.ErrPasswordTooLong},
		{name: "empty is too short", password: "", wantErr: user.ErrPasswordTooShort},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := user.ValidateNewPassword(tt.password); !errors.Is(err, tt.wantErr) {
				t.Fatalf("ValidateNewPassword() = %v, want %v", err, tt.wantErr)
			}
		})
	}
}

func TestNormalizeDisplayName(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		wantErr error
	}{
		{name: "surrounding whitespace is removed", input: "  Tatsuma \n", want: "Tatsuma"},
		{name: "whitespace only is empty", input: " \t　 ", wantErr: user.ErrDisplayNameEmpty},
		{name: "empty", input: "", wantErr: user.ErrDisplayNameEmpty},
		{name: "100 code points are accepted", input: strings.Repeat("あ", 100), want: strings.Repeat("あ", 100)},
		{name: "101 code points are rejected", input: strings.Repeat("あ", 101), wantErr: user.ErrDisplayNameTooLong},
		{name: "length is counted after trimming", input: " " + strings.Repeat("a", 100) + " ", want: strings.Repeat("a", 100)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := user.NormalizeDisplayName(tt.input)
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Fatalf("NormalizeDisplayName() = %q, %v; want %q, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
