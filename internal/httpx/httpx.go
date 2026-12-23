// Package httpx holds what every HTTP handler needs: reading requests, writing JSON, and answering
// errors.
package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/amrylil/dockpilot/internal/apperr"
	"github.com/amrylil/dockpilot/internal/db"
)

const maxJSONBodyBytes = 1 << 20 // 1 MiB

// Case maps a known error to the response it gets.
type Case struct {
	err     error
	status  int
	message string
}

// On answers err with status and message, or with the text of the error itself if message is empty.
//
// The web UI translates messages by their exact text, so changing one also means changing
// serverMessages in web/src/lib/locales/id.ts.
func On(err error, status int, message string) Case {
	return Case{err, status, message}
}

// NotFound answers db.ErrNotFound with "<what> not found".
func NotFound(what string) Case {
	return On(db.ErrNotFound, http.StatusNotFound, what+" not found")
}

var statusOf = map[apperr.Kind]int{
	apperr.KindInvalid:      http.StatusBadRequest,
	apperr.KindUnauthorized: http.StatusUnauthorized,
	apperr.KindForbidden:    http.StatusForbidden,
	apperr.KindNotFound:     http.StatusNotFound,
	apperr.KindConflict:     http.StatusConflict,
	apperr.KindUnavailable:  http.StatusServiceUnavailable,
	apperr.KindUpstream:     http.StatusBadGateway,
}

// Fail answers a request that failed with err: as the first matching case, or as the kind of an
// apperr.Error. Anything else is logged and answered as an internal server error with the message
// fallback. The caller must return afterwards.
func Fail(logger *slog.Logger, w http.ResponseWriter, r *http.Request, err error, fallback string, cases ...Case) {
	for _, c := range cases {
		if !errors.Is(err, c.err) {
			continue
		}
		message := c.message
		if message == "" {
			message = err.Error()
		}
		WriteError(w, c.status, message)
		return
	}
	var appErr *apperr.Error
	if errors.As(err, &appErr) {
		if status, ok := statusOf[appErr.Kind]; ok {
			WriteError(w, status, appErr.Message)
			return
		}
		fallback = appErr.Message
	}
	logger.Error(fallback, "method", r.Method, "path", r.URL.Path, "error", err)
	WriteError(w, http.StatusInternalServerError, fallback)
}

// WriteJSON sends payload as the response.
func WriteJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

// WriteError sends {"error": message}.
func WriteError(w http.ResponseWriter, status int, message string) {
	WriteJSON(w, status, map[string]string{"error": message})
}

// DecodeJSON decodes the request body into dst. It refuses large bodies and data after the value.
func DecodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxJSONBodyBytes)
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		return err
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("unexpected trailing data")
	}
	return nil
}

// ReadJSON is DecodeJSON that writes the error response itself when it fails.
func ReadJSON(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := DecodeJSON(w, r, dst); err != nil {
		WriteError(w, http.StatusBadRequest, "invalid request payload")
		return false
	}
	return true
}

// ReadID parses the {id} parameter, which identifies what, writing the error response itself when
// it fails.
func ReadID(w http.ResponseWriter, r *http.Request, what string) (int64, bool) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		WriteError(w, http.StatusBadRequest, "invalid "+what+" id")
		return 0, false
	}
	return id, true
}
