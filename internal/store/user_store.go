package store

import (
	"crypto/sha256"
	"database/sql"
	"errors"
	"time"

	"github.com/jackc/pgconn"
	"golang.org/x/crypto/bcrypt"
)

var (
	ErrDuplicateUsername = errors.New("username is already taken")
	ErrDuplicateEmail    = errors.New("email is already registered")
)

// BcryptCost is lowered by tests only.
var BcryptCost = 12

type password struct {
	plaintext *string
	hash      []byte
}

func (p *password) Set(plaintext string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(plaintext), BcryptCost)
	if err != nil {
		return err
	}

	p.plaintext = &plaintext
	p.hash = hash
	return nil
}

func (p *password) Matches(plaintext string) (bool, error) {
	err := bcrypt.CompareHashAndPassword(p.hash, []byte(plaintext))
	if err != nil {
		switch {
		case errors.Is(err, bcrypt.ErrMismatchedHashAndPassword):
			return false, nil
		default:

			return false, err
		}
	}
	return true, nil
}

type User struct {
	ID           int       `json:"id"`
	Username     string    `json:"username"`
	Email        string    `json:"email"`
	PasswordHash password  `json:"-"`
	Bio          string    `json:"bio"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

var AnonymousUser = &User{}

func (u *User) IsAnonymous() bool {
	return u == AnonymousUser
}

type PostgresUserStore struct {
	db *sql.DB
}

func NewPostgresUserStore(db *sql.DB) *PostgresUserStore {
	return &PostgresUserStore{db: db}
}

type UserStore interface {
	CreateUser(user *User) error
	GetUserByUsername(username string) (*User, error)
	UpdateUser(user *User) error
	GetUserToken(scope, tokenPlainText string) (*User, error)
}

func (s *PostgresUserStore) CreateUser(user *User) error {
	err := s.db.QueryRow(`
		INSERT INTO users (username, email, password_hash, bio)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at, updated_at`,
		user.Username, user.Email, user.PasswordHash.hash, user.Bio,
	).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt)

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" { // unique_violation
		switch pgErr.ConstraintName {
		case "users_username_key":
			return ErrDuplicateUsername
		case "users_email_key":
			return ErrDuplicateEmail
		}
	}
	return err
}

func (s *PostgresUserStore) GetUserByUsername(username string) (*User, error) {
	return s.queryUser(`SELECT `+userColumns+` FROM users u WHERE username = $1`, username)
}

func (s *PostgresUserStore) UpdateUser(user *User) error {
	return requireRow(s.db.Exec(`
		UPDATE users SET username = $1, email = $2, bio = $3, updated_at = NOW()
		WHERE id = $4`,
		user.Username, user.Email, user.Bio, user.ID))
}

// GetUserToken returns the user owning an unexpired token, or nil, nil.
func (s *PostgresUserStore) GetUserToken(scope, plaintextToken string) (*User, error) {
	hash := sha256.Sum256([]byte(plaintextToken))
	return s.queryUser(`
		SELECT `+userColumns+`
		FROM users u JOIN tokens t ON t.user_id = u.id
		WHERE t.hash = $1 AND t.scope = $2 AND t.expiry > NOW()`,
		hash[:], scope)
}

const userColumns = `u.id, u.username, u.email, u.password_hash, COALESCE(u.bio, ''), u.created_at, u.updated_at`

// queryUser returns nil, nil when no row matches.
func (s *PostgresUserStore) queryUser(query string, args ...any) (*User, error) {
	u := &User{}
	err := s.db.QueryRow(query, args...).Scan(&u.ID, &u.Username, &u.Email, &u.PasswordHash.hash, &u.Bio, &u.CreatedAt, &u.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return u, nil
}
