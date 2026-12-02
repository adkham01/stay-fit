package api

import (
	"log"
	"net/http"

	"github.com/adkham01/stay_fit/internal/utils"
)

func writeError(w http.ResponseWriter, status int, msg string) {
	utils.WriteJson(w, status, utils.Envelope{"error": msg})
}

func serverError(w http.ResponseWriter, logger *log.Logger, err error) {
	logger.Printf("ERROR %v", err)
	writeError(w, http.StatusInternalServerError, "internal server error")
}

func writeValidationErrors(w http.ResponseWriter, errs fieldErrors) {
	utils.WriteJson(w, http.StatusBadRequest, utils.Envelope{"error": "validation failed", "fields": errs})
}
