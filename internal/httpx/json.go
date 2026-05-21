package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"org-structure-api/internal/domain"
)

type errorEnvelope struct {
	Error *domain.AppError `json:"error"`
}

func DecodeJSON(r *http.Request, dst any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return domain.NewBadRequest("invalid_json", "request body contains invalid JSON")
	}

	if err := decoder.Decode(&struct{}{}); err != nil && !errors.Is(err, io.EOF) {
		return domain.NewBadRequest("invalid_json", "request body must contain only one JSON object")
	}

	return nil
}

func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func WriteError(w http.ResponseWriter, err error) {
	var appErr *domain.AppError
	if errors.As(err, &appErr) {
		WriteJSON(w, appErr.StatusCode, errorEnvelope{Error: appErr})
		return
	}

	WriteJSON(w, http.StatusInternalServerError, errorEnvelope{
		Error: &domain.AppError{
			StatusCode: http.StatusInternalServerError,
			Code:       "internal_error",
			Message:    "internal server error",
		},
	})
}
