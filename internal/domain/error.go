package domain

import (
	"errors"
	"fmt"
)

type ErrorCode string

const (
	ErrCodeUnknown          ErrorCode = "UNKNOWN"
	ErrCodeNotAuthenticated ErrorCode = "NOT_AUTHENTICATED"
	ErrCodePremiumRequired  ErrorCode = "PREMIUM_REQUIRED"
	ErrCodeNetwork          ErrorCode = "NETWORK_ERROR"
	ErrCodeTrackUnavailable ErrorCode = "TRACK_UNAVAILABLE"
	ErrCodeInvalidURI       ErrorCode = "INVALID_URI"
	ErrCodeAuthCancelled    ErrorCode = "AUTH_CANCELLED"
	ErrCodePlaybackEngine   ErrorCode = "PLAYBACK_ENGINE"
)

var (
	ErrNotAuthenticated = errors.New("user is not authenticated")
	ErrPremiumRequired  = errors.New("spotify premium account is required for playback")
	ErrNetwork          = errors.New("network connection lost")
	ErrTrackUnavailable = errors.New("track is unavailable")
	ErrInvalidURI       = errors.New("invalid spotify uri")
	ErrAuthCancelled    = errors.New("authentication cancelled")
	ErrEngineOffline    = errors.New("soloist audio engine is not connected")
	ErrEngineNotLinked  = errors.New("soloist is not linked to a spotify account")
	ErrDeviceNotFound   = errors.New("spotify connect device is unavailable")
	ErrJamActive        = errors.New("playback source cannot be changed while a jam is active")
)

type AppError struct {
	Code    ErrorCode `json:"code"`
	Message string    `json:"message"`
	Cause   error     `json:"-"`
}

func (e *AppError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s (%v)", e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func (e *AppError) Unwrap() error {
	return e.Cause
}

func NewAppError(code ErrorCode, message string, cause error) *AppError {
	return &AppError{
		Code:    code,
		Message: message,
		Cause:   cause,
	}
}
