package noapay

import (
	"encoding/json"
	"fmt"
)

type APIError struct {
	StatusCode int
	Code       string
	Message    string
	Data       json.RawMessage
	RequestID  string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("noapay %d %s: %s", e.StatusCode, e.Code, e.Message)
}

func (e *APIError) IsRetryable() bool {
	if e.StatusCode == 429 {
		return true
	}
	return e.StatusCode >= 500
}

type Envelope struct {
	Success   bool            `json:"success"`
	Data      json.RawMessage `json:"data"`
	Error     *string         `json:"error"`
	ErrorCode *string         `json:"error_code"`
	RequestID string          `json:"request_id,omitempty"`
}
