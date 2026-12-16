package app

import (
	"errors"
	"fmt"
)

// Error is a domain error with a stable machine-readable code for the API.
type Error struct {
	Kind    Kind
	Code    string // e.g. "edit_window_closed"
	Message string // Russian text shown to people
}

type Kind int

const (
	KindInvalid Kind = iota + 1
	KindNotFound
	KindForbidden
	KindConflict
	KindUnauthorized
	KindLocked
	KindTooMany
)

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

func Invalid(code, msg string) error   { return &Error{KindInvalid, code, msg} }
func NotFound(code, msg string) error  { return &Error{KindNotFound, code, msg} }
func Forbidden(code, msg string) error { return &Error{KindForbidden, code, msg} }
func Conflict(code, msg string) error  { return &Error{KindConflict, code, msg} }
func Locked(code, msg string) error    { return &Error{KindLocked, code, msg} }

var ErrForbidden = Forbidden("forbidden", "Недостаточно прав")

// AsError extracts a domain error.
func AsError(err error) (*Error, bool) {
	var e *Error
	ok := errors.As(err, &e)
	return e, ok
}
