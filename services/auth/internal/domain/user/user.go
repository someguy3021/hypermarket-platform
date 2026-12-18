// Package user is the auth domain: identities and roles. Stdlib-only.
package user

import (
	"errors"
	"fmt"
	"unicode/utf8"
)

// Role is the authorization role; authorization policy itself lives with
// the resources (admin API), not here.
type Role string

const (
	RoleBuyer  Role = "buyer"
	RoleSeller Role = "seller"
	RoleAdmin  Role = "admin"
)

// User is the identity aggregate.
type User struct {
	ID       string
	Username string
	Role     Role
}

var (
	// ErrNotFound means no such user.
	ErrNotFound = errors.New("user: not found")
	// ErrInvalid signals malformed identity input.
	ErrInvalid = errors.New("user: invalid")
	// ErrUsernameTaken is a domain outcome of registration.
	ErrUsernameTaken = errors.New("user: username taken")
	// ErrBadCredentials wraps failed logins without leaking the cause.
	ErrBadCredentials = errors.New("user: bad credentials")
)

// ValidateNew enforces username/password shape rules.
func ValidateNew(username, password string) error {
	n := utf8.RuneCountInString(username)
	switch {
	case n < 3 || n > 32:
		return fmt.Errorf("%w: username must be 3..32 chars", ErrInvalid)
	case utf8.RuneCountInString(password) < 8:
		return fmt.Errorf("%w: password must be at least 8 chars", ErrInvalid)
	default:
		return nil
	}
}
