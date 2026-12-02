package api

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"github.com/adkham01/stay_fit/internal/store"
	"github.com/adkham01/stay_fit/internal/tokens"
	"github.com/adkham01/stay_fit/internal/utils"
)

type TokenHandler struct {
	tokenStore store.TokenStore
	userStore  store.UserStore
	logger     *log.Logger
}

type createTokenRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

func NewTokenHandler(tokenStore store.TokenStore, userStore store.UserStore, logger *log.Logger) *TokenHandler {
	return &TokenHandler{tokenStore: tokenStore, userStore: userStore, logger: logger}
}

func (h *TokenHandler) HandleCreateToken(w http.ResponseWriter, r *http.Request) {
	var req createTokenRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	user, err := h.userStore.GetUserByUsername(req.Username)
	if err != nil {
		serverError(w, h.logger, err)
		return
	}
	// Unknown user and wrong password look the same, so usernames can't be probed.
	if user == nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	ok, err := user.PasswordHash.Matches(req.Password)
	if err != nil {
		serverError(w, h.logger, err)
		return
	}
	if !ok {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	token, err := h.tokenStore.CreateNewToken(user.ID, 24*time.Hour, tokens.ScopeAuth)
	if err != nil {
		serverError(w, h.logger, err)
		return
	}
	utils.WriteJson(w, http.StatusOK, utils.Envelope{"auth_token": token})
}
