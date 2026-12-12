package httpapi

import (
	"encoding/json"
	"net/http"
)

// problem is an RFC 9457 Problem Details response.
type problem struct {
	Detail string `json:"detail,omitempty"`
	Row    int    `json:"row,omitempty"`
	Status int    `json:"status"`
	Title  string `json:"title"`
	Type   string `json:"type,omitempty"`
}

// writeProblem writes a Problem Details response.
func writeProblem(w http.ResponseWriter, p problem) {
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}

// writeInternalError writes a 500 Problem Details response.
func writeInternalError(w http.ResponseWriter) {
	writeProblem(w, problem{
		Status: http.StatusInternalServerError,
		Title:  "Internal error",
	})
}

// writeNotFound writes a 404 Problem Details response.
func writeNotFound(w http.ResponseWriter, detail string) {
	writeProblem(w, problem{
		Detail: detail,
		Status: http.StatusNotFound,
		Title:  "Not found",
	})
}
