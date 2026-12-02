package api

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"

	"github.com/adkham01/stay_fit/internal/store"
	"github.com/adkham01/stay_fit/internal/utils"
)

type registerUserRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Bio      string `json:"bio"`
}

type UserHandler struct {
	userStore store.UserStore
	logger    *log.Logger
}

func NewUserHandler(store store.UserStore, logger *log.Logger) *UserHandler {
	return &UserHandler{userStore: store, logger: logger}
}

func (h *UserHandler) HandleRegisterUser(w http.ResponseWriter, r *http.Request) {
	var req registerUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if errs := validateRegistration(&req); len(errs) > 0 {
		writeValidationErrors(w, errs)
		return
	}

	user := &store.User{Username: req.Username, Email: req.Email, Bio: req.Bio}
	if err := user.PasswordHash.Set(req.Password); err != nil {
		serverError(w, h.logger, err)
		return
	}

	err := h.userStore.CreateUser(user)
	switch {
	case errors.Is(err, store.ErrDuplicateUsername), errors.Is(err, store.ErrDuplicateEmail):
		writeError(w, http.StatusConflict, err.Error())
	case err != nil:
		serverError(w, h.logger, err)
	default:
		utils.WriteJson(w, http.StatusCreated, utils.Envelope{"user": user})
	}
}
