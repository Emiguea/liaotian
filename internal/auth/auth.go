package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

var (
	ErrUserNotFound   = errors.New("user not found")
	ErrUserExists     = errors.New("user already exists")
	ErrInvalidPassword = errors.New("invalid password")
)

type User struct {
	UserID       string `json:"user_id"`
	Username     string `json:"username"`
	PasswordHash string `json:"password_hash"`
	CreatedAt    int64  `json:"created_at"`
}

type UserStore interface {
	Register(username, password string) (*User, error)
	Authenticate(username, password string) (*User, error)
	GetByUsername(username string) (*User, error)
	GetByUserID(userID string) (*User, error)
	ListUsers() []*User
}

type MemoryUserStore struct {
	byUserID   sync.Map
	byUsername sync.Map
}

func NewMemoryUserStore() *MemoryUserStore {
	return &MemoryUserStore{}
}

func generateUserID() string {
	bytes := make([]byte, 16)
	if _, err := rand.Read(bytes); err != nil {
		return ""
	}
	return hex.EncodeToString(bytes)
}

func hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(bytes), nil
}

func verifyPassword(hashedPassword, password string) bool {
	err := bcrypt.CompareHashAndPassword([]byte(hashedPassword), []byte(password))
	return err == nil
}

func (s *MemoryUserStore) Register(username, password string) (*User, error) {
	if _, exists := s.byUsername.Load(username); exists {
		return nil, ErrUserExists
	}

	passwordHash, err := hashPassword(password)
	if err != nil {
		return nil, err
	}

	user := &User{
		UserID:       generateUserID(),
		Username:     username,
		PasswordHash: passwordHash,
		CreatedAt:    0,
	}

	s.byUserID.Store(user.UserID, user)
	s.byUsername.Store(username, user)

	return user, nil
}

func (s *MemoryUserStore) Authenticate(username, password string) (*User, error) {
	userVal, exists := s.byUsername.Load(username)
	if !exists {
		return nil, ErrUserNotFound
	}

	user := userVal.(*User)
	if !verifyPassword(user.PasswordHash, password) {
		return nil, ErrInvalidPassword
	}

	return user, nil
}

func (s *MemoryUserStore) GetByUsername(username string) (*User, error) {
	userVal, exists := s.byUsername.Load(username)
	if !exists {
		return nil, ErrUserNotFound
	}
	return userVal.(*User), nil
}

func (s *MemoryUserStore) GetByUserID(userID string) (*User, error) {
	userVal, exists := s.byUserID.Load(userID)
	if !exists {
		return nil, ErrUserNotFound
	}
	return userVal.(*User), nil
}

func (s *MemoryUserStore) ListUsers() []*User {
	var users []*User
	s.byUserID.Range(func(_, value interface{}) bool {
		users = append(users, value.(*User))
		return true
	})
	return users
}

type AuthManager struct {
	store UserStore
}

func NewAuthManager(store UserStore) *AuthManager {
	return &AuthManager{
		store: store,
	}
}

func (m *AuthManager) Register(username, password string) (*User, error) {
	if username == "" || password == "" {
		return nil, errors.New("username and password cannot be empty")
	}
	if len(username) < 2 || len(username) > 32 {
		return nil, errors.New("username must be between 2 and 32 characters")
	}
	if len(password) < 6 {
		return nil, errors.New("password must be at least 6 characters")
	}
	return m.store.Register(username, password)
}

func (m *AuthManager) Login(username, password string) (*User, error) {
	return m.store.Authenticate(username, password)
}

func (m *AuthManager) GetUser(username string) (*User, error) {
	return m.store.GetByUsername(username)
}
