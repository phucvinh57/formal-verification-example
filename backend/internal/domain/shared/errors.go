// Package shared is the kernel used by every bounded context. Money is in cents.
package shared

import (
	"errors"
	"fmt"
)

var (
	ErrNotFound = errors.New("not found")
	// ErrDuplicate means a repository refused a row that already exists.
	ErrDuplicate = errors.New("duplicate")
)

type ErrorKind int

const (
	KindInvalid ErrorKind = iota
	KindConflict
	KindPayment
)

// Error is a problem the customer can be told about.
type Error struct {
	Kind    ErrorKind
	Message string
	// Code lets clients recognise a problem that they handle in a special way.
	Code string
}

func (e *Error) Error() string { return e.Message }

func Invalid(format string, args ...any) error {
	return &Error{Kind: KindInvalid, Message: fmt.Sprintf(format, args...)}
}

func Conflict(format string, args ...any) error {
	return &Error{Kind: KindConflict, Message: fmt.Sprintf(format, args...)}
}
