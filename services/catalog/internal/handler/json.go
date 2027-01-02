// Package handler atiende las peticiones HTTP de catalog.
package handler

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorResponse struct {
	Error errorDetail `json:"error"`
}

func writeJSON(w http.ResponseWriter, logger *slog.Logger, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		logger.Error("no se pudo escribir la respuesta JSON", "error", err)
	}
}

func writeError(w http.ResponseWriter, logger *slog.Logger, status int, code, message string) {
	writeJSON(w, logger, status, errorResponse{Error: errorDetail{Code: code, Message: message}})
}

// writeInternalError guarda el error real en los logs y al cliente le da un mensaje genérico.
func writeInternalError(w http.ResponseWriter, logger *slog.Logger, action string, err error) {
	logger.Error(action+" falló", "error", err)
	writeError(w, logger, http.StatusInternalServerError, "internal_error", "ocurrió un error interno, intenta más tarde")
}
