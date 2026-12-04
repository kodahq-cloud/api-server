package utils

import "fmt"

// AppError represents an application-specific error containing an HTTP status code and message
type AppError struct {
	Code    int    `json:"code"`
	Message string `json:"msg"`
	Err     error  `json:"-"`
}

func (e *AppError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

func (e *AppError) Unwrap() error {
	return e.Err
}

// NewAppError constructs a new AppError with status code and message
func NewAppError(code int, message string, err ...error) *AppError {
	var origErr error
	if len(err) > 0 {
		origErr = err[0]
	}
	return &AppError{
		Code:    code,
		Message: message,
		Err:     origErr,
	}
}
