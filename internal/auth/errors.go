package auth

import "errors"

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrInvalidCredentials = errors.New("invalid username/email or password")
	ErrUserAlreadyExists  = errors.New("username or email is already registered")
	ErrUnauthorized       = errors.New("sign in to continue")
	ErrPasswordUnchanged  = errors.New("choose a different password")
)

type ValidationError struct{ Message string }

func (e *ValidationError) Error() string { return e.Message }
