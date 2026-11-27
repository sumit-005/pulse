package main

import "net/http"

// errorResponse is the one shape every error from this API takes:
//
//	{"error": {"code": "validation_failed", "message": "...", "fields": {"email": "..."}}}
//
// code is stable and meant for programs (the dashboard switches on it);
// message is for humans and may change. fields is only present for validation errors.
type errorResponse struct {
	Error errorBody `json:"error"`
}

type errorBody struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"` // omitempty: left out of the JSON when nil
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Error: errorBody{Code: code, Message: message}})
}

func writeValidationError(w http.ResponseWriter, fields map[string]string) {
	writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: errorBody{
		Code:    "validation_failed",
		Message: "Some fields are invalid.",
		Fields:  fields,
	}})
}
