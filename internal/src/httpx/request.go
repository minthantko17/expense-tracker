package httpx

import (
	"encoding/json"
	"net/http"
)

// Reads JSON body into a T (max 1 MB, unknown fields rejected)
func DecodeJSON[T any](w http.ResponseWriter, r *http.Request) (T, bool) {
	var v T
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 2^20 = 1 MB
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&v); err != nil {
		Error(w, http.StatusBadRequest, "invalid json body")
		return v, false
	}
	return v, true
}
