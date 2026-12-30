package repo

import "errors"

var (
	// ErrNotFound is returned when a resource does not exist or belongs to another user.
	ErrNotFound = errors.New("resource not found")
	// ErrInvalidInput is returned when caller-supplied arguments violate domain invariants.
	ErrInvalidInput = errors.New("invalid input")
)
