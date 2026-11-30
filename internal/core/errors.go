package core

import "errors"

type Error struct {
	Code       string `json:"code"`
	Message    string `json:"message"`
	HTTPStatus int    `json:"status"`
	Stage      string `json:"stage,omitempty"`
	Retryable  bool   `json:"retryable"`
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }
func Invalid(code, message string) *Error {
	return &Error{Code: code, Message: message, HTTPStatus: 400}
}
func NotFound() *Error {
	return &Error{Code: "NOT_FOUND", Message: "resource not found", HTTPStatus: 404}
}
func Conflict(code, message string) *Error {
	return &Error{Code: code, Message: message, HTTPStatus: 409}
}
func Unauthorized() *Error {
	return &Error{Code: "UNAUTHORIZED", Message: "valid access credential required", HTTPStatus: 401}
}
func AsError(err error) *Error {
	var p *Error
	if errors.As(err, &p) {
		return p
	}
	return &Error{Code: "INTERNAL_ERROR", Message: "internal operation failed", HTTPStatus: 500}
}

var ErrLeaseLost = &Error{Code: "LEASE_LOST", Message: "execution lease no longer belongs to this instance", HTTPStatus: 409, Stage: "runtime"}
