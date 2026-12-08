package user

import (
	"errors"
	"strings"
	"unicode/utf8"
)

type Email string

func (e Email) String() string { return string(e) }

type User struct {
	ID          string
	Email       Email
	DisplayName string
}

const (
	MinPasswordRunes    = 15
	MaxPasswordBytes    = 72
	MaxDisplayNameRunes = 100
)

var (
	ErrPasswordTooShort   = errors.New("password is too short")
	ErrPasswordTooLong    = errors.New("password exceeds the bcrypt byte limit")
	ErrDisplayNameEmpty   = errors.New("display name is empty")
	ErrDisplayNameTooLong = errors.New("display name is too long")
)

func ValidateNewPassword(password string) error {
	if utf8.RuneCountInString(password) < MinPasswordRunes {
		return ErrPasswordTooShort
	}
	if len(password) > MaxPasswordBytes {
		return ErrPasswordTooLong
	}
	return nil
}

func NormalizeDisplayName(name string) (string, error) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	if n == 0 {
		return "", ErrDisplayNameEmpty
	}
	if n > MaxDisplayNameRunes {
		return "", ErrDisplayNameTooLong
	}
	return name, nil
}
