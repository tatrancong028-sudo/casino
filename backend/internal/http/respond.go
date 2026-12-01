package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/tatrancong028-sudo/casino/internal/game"
	"github.com/tatrancong028-sudo/casino/internal/store"
	"github.com/tatrancong028-sudo/casino/internal/wallet"
)

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code, msg string) {
	var body errorBody
	body.Error.Code = code
	body.Error.Message = msg
	writeJSON(w, status, body)
}

func writeErr(w http.ResponseWriter, err error) {
	if err == nil {
		return
	}
	if ce, ok := err.(*game.CodeError); ok {
		status := http.StatusBadRequest
		switch ce.Code {
		case "insufficient_funds":
			status = http.StatusConflict
		case "user_locked", "phase_locked", "round_not_voidable":
			status = http.StatusConflict
		case "duplicate":
			status = http.StatusOK
		}
		writeError(w, status, ce.Code, ce.Error())
		return
	}
	switch {
	case errors.Is(err, wallet.ErrAmount):
		writeError(w, http.StatusBadRequest, "invalid_amount", err.Error())
	case errors.Is(err, store.ErrInsufficient), errors.Is(err, wallet.ErrInsufficient):
		writeError(w, http.StatusConflict, "insufficient_funds", "insufficient funds")
	case errors.Is(err, store.ErrUserLocked), errors.Is(err, wallet.ErrUserLocked):
		writeError(w, http.StatusConflict, "user_locked", "user is locked")
	case errors.Is(err, store.ErrNotFound), errors.Is(err, wallet.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "not found")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "conflict", "already exists")
	default:
		writeError(w, http.StatusInternalServerError, "internal", "internal error")
	}
}

func decodeJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}
