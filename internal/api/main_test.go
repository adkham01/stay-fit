package api

import (
	"os"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/adkham01/stay_fit/internal/store"
)

// Full-strength bcrypt makes every hash take ~0.3s (seconds under -race).
// The tests check behaviour, not hash strength, so use the minimum cost.
func TestMain(m *testing.M) {
	store.BcryptCost = bcrypt.MinCost
	os.Exit(m.Run())
}
