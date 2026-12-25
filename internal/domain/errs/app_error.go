package errs

import "errors"

// AppError carries a canonical error code, safe client message, optional structured
// details, and an optional wrapped underlying error.
type AppError struct {
	Code    Code
	Message string
	Details map[string]any
	Err     error
}

// Error satisfies the error interface.
func (e *AppError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message != "" {
		return string(e.Code) + ": " + e.Message
	}
	if e.Err != nil {
		return string(e.Code) + ": " + e.Err.Error()
	}
	return string(e.Code)
}

// Unwrap returns the wrapped error, if any.
func (e *AppError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// New constructs an AppError with the given canonical code and message.
func New(code Code, message string) *AppError {
	return &AppError{Code: code, Message: message}
}

// WithDetails constructs an AppError carrying structured details.
func WithDetails(code Code, message string, details map[string]any) *AppError {
	return &AppError{Code: code, Message: message, Details: details}
}

// Wrap constructs an AppError wrapping an underlying error.
func Wrap(code Code, message string, err error) *AppError {
	return &AppError{Code: code, Message: message, Err: err}
}

// AsAppError extracts an *AppError from err if present.
func AsAppError(err error) (*AppError, bool) {
	if err == nil {
		return nil, false
	}
	var ae *AppError
	if errors.As(err, &ae) {
		return ae, true
	}
	return nil, false
}
