package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type fakeUserStore struct {
	mu      sync.Mutex
	byEmail map[string]User
	byName  map[string]bool
}

func newFakeUserStore() *fakeUserStore {
	return &fakeUserStore{
		byEmail: make(map[string]User),
		byName:  make(map[string]bool),
	}
}

func (f *fakeUserStore) CreateUser(_ context.Context, u User) (User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, exists := f.byEmail[u.Email]; exists || f.byName[u.Username] {
		return User{}, ErrDuplicateUser
	}
	u.ID = "user-" + u.Username
	u.CreatedAt = time.Now().UTC()
	f.byEmail[u.Email] = u
	f.byName[u.Username] = true
	return u, nil
}

func (f *fakeUserStore) GetUserByEmail(_ context.Context, email string) (User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	u, ok := f.byEmail[email]
	if !ok {
		return User{}, ErrNotFound
	}
	return u, nil
}

func (f *fakeUserStore) UpgradeUserToArtist(_ context.Context, userID string) (User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	for email, u := range f.byEmail {
		if u.ID == userID {
			u.Role = "artist"
			f.byEmail[email] = u
			return u, nil
		}
	}
	return User{}, ErrNotFound
}

func TestPasswordHashAndVerify(t *testing.T) {
	hash, err := HashPassword("supersecret123")
	if err != nil {
		t.Fatalf("HashPassword error: %v", err)
	}

	tests := []struct {
		name     string
		password string
		encoded  string
		wantOK   bool
		wantErr  bool
	}{
		{name: "matching password", password: "supersecret123", encoded: hash, wantOK: true},
		{name: "wrong password", password: "wrongpassword", encoded: hash, wantOK: false},
		{name: "malformed hash", password: "supersecret123", encoded: "not-a-hash", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ok, err := VerifyPassword(tc.password, tc.encoded)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if ok != tc.wantOK {
				t.Errorf("ok = %v, want %v", ok, tc.wantOK)
			}
		})
	}
}

func TestTokenManager(t *testing.T) {
	tm := NewTokenManager("test-secret", time.Hour)
	now := time.Now()

	validTok, err := tm.Issue("u1", "user", now)
	if err != nil {
		t.Fatalf("Issue error: %v", err)
	}
	expiredTok, err := tm.Issue("u1", "user", now.Add(-2*time.Hour))
	if err != nil {
		t.Fatalf("Issue expired error: %v", err)
	}

	tests := []struct {
		name    string
		token   string
		wantUID string
		wantErr bool
	}{
		{name: "valid token", token: validTok, wantUID: "u1"},
		{name: "expired token", token: expiredTok, wantErr: true},
		{name: "tampered token", token: validTok + "x", wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			claims, err := tm.Parse(tc.token)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tc.wantErr)
			}
			if !tc.wantErr && claims.UserID != tc.wantUID {
				t.Errorf("UserID = %q, want %q", claims.UserID, tc.wantUID)
			}
		})
	}
}

func TestServiceRegisterAndLogin(t *testing.T) {
	store := newFakeUserStore()
	tokens := NewTokenManager("secret", time.Hour)
	svc := NewService(store, tokens)

	regTests := []struct {
		name    string
		input   RegisterInput
		wantErr error
	}{
		{
			name:    "valid registration",
			input:   RegisterInput{Email: "artist@example.com", Password: "password123", Username: "dj_muse"},
			wantErr: nil,
		},
		{
			name:    "duplicate email",
			input:   RegisterInput{Email: "artist@example.com", Password: "password123", Username: "other_user"},
			wantErr: ErrDuplicateUser,
		},
		{
			name:    "invalid email",
			input:   RegisterInput{Email: "bad", Password: "password123", Username: "valid_user"},
			wantErr: ErrValidation,
		},
		{
			name:    "invalid username",
			input:   RegisterInput{Email: "new@example.com", Password: "password123", Username: "Bad Name!"},
			wantErr: ErrValidation,
		},
		{
			name:    "short password",
			input:   RegisterInput{Email: "new@example.com", Password: "123", Username: "valid_user"},
			wantErr: ErrValidation,
		},
	}

	for _, tc := range regTests {
		t.Run("register/"+tc.name, func(t *testing.T) {
			res, err := svc.Register(context.Background(), tc.input)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && res.Token == "" {
				t.Error("expected non-empty token")
			}
		})
	}

	// Seed a suspended account to verify login rejection.
	suspendedHash, _ := HashPassword("password123")
	store.byEmail["banned@example.com"] = User{
		ID:           "user-banned",
		Email:        "banned@example.com",
		PasswordHash: suspendedHash,
		Username:     "banned",
		Role:         "user",
		Status:       "suspended",
	}

	loginTests := []struct {
		name    string
		input   LoginInput
		wantErr error
	}{
		{name: "valid login", input: LoginInput{Email: "artist@example.com", Password: "password123"}},
		{name: "wrong password", input: LoginInput{Email: "artist@example.com", Password: "wrong"}, wantErr: ErrInvalidCredentials},
		{name: "unknown email", input: LoginInput{Email: "nobody@example.com", Password: "password123"}, wantErr: ErrInvalidCredentials},
		{name: "suspended account", input: LoginInput{Email: "banned@example.com", Password: "password123"}, wantErr: ErrAccountSuspended},
	}

	for _, tc := range loginTests {
		t.Run("login/"+tc.name, func(t *testing.T) {
			res, err := svc.Login(context.Background(), tc.input)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if tc.wantErr == nil && res.Token == "" {
				t.Error("expected non-empty token")
			}
		})
	}

	if role := store.byEmail["artist@example.com"].Role; role != "listener" {
		t.Fatalf("default role = %q, want listener", role)
	}
	upgraded, err := svc.UpgradeToArtist(context.Background(), "user-dj_muse")
	if err != nil || upgraded.User.Role != "artist" || upgraded.Token == "" {
		t.Fatalf("UpgradeToArtist = (%+v, %v), want artist role + token", upgraded, err)
	}
}

func TestRequireAuthMiddleware(t *testing.T) {
	tm := NewTokenManager("secret", time.Hour)
	validTok, _ := tm.Issue("u42", "user", time.Now())

	protected := RequireAuth(tm, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := IdentityFromContext(r.Context())
		if !ok || id.UserID != "u42" {
			http.Error(w, "missing identity", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	tests := []struct {
		name       string
		authHeader string
		wantStatus int
	}{
		{name: "valid bearer token", authHeader: "Bearer " + validTok, wantStatus: http.StatusOK},
		{name: "missing header", authHeader: "", wantStatus: http.StatusUnauthorized},
		{name: "invalid token", authHeader: "Bearer bad-token", wantStatus: http.StatusUnauthorized},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/me", nil)
			if tc.authHeader != "" {
				req.Header.Set("Authorization", tc.authHeader)
			}
			rec := httptest.NewRecorder()
			protected.ServeHTTP(rec, req)

			if rec.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
		})
	}
}
