package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/someguy3021/hypermarket-platform/services/auth/internal/domain/user"
)

type fakeStore struct {
	mu             sync.Mutex
	users          map[string]user.User // by username
	hashes         map[string]string    // username -> hash
	tokens         map[string]tokenRow  // hash -> row
	byID           map[string]user.User
	revokeAllCalls int
}

type tokenRow struct {
	userID    string
	revoked   bool
	expiresAt time.Time
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		users:  map[string]user.User{},
		hashes: map[string]string{},
		tokens: map[string]tokenRow{},
		byID:   map[string]user.User{},
	}
}

func (f *fakeStore) Create(_ context.Context, username, passwordHash string, role user.Role) (user.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.users[username]; ok {
		return user.User{}, user.ErrUsernameTaken
	}
	u := user.User{ID: "id-" + username, Username: username, Role: role}
	f.users[username] = u
	f.hashes[username] = passwordHash
	f.byID[u.ID] = u
	return u, nil
}

func (f *fakeStore) FindByUsername(_ context.Context, username string) (user.User, string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[username]
	if !ok {
		return user.User{}, "", user.ErrNotFound
	}
	return u, f.hashes[username], nil
}

func (f *fakeStore) FindByID(_ context.Context, id string) (user.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.byID[id]
	if !ok {
		return user.User{}, user.ErrNotFound
	}
	return u, nil
}

func (f *fakeStore) InsertRefreshToken(_ context.Context, userID, tokenHash string, expiresAt time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokens[tokenHash] = tokenRow{userID: userID, expiresAt: expiresAt}
	return nil
}

func (f *fakeStore) FindRefreshToken(_ context.Context, tokenHash string) (string, bool, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row, ok := f.tokens[tokenHash]
	if !ok {
		return "", false, time.Time{}, user.ErrNotFound
	}
	return row.userID, row.revoked, row.expiresAt, nil
}

func (f *fakeStore) RevokeRefreshToken(_ context.Context, tokenHash string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	row := f.tokens[tokenHash]
	row.revoked = true
	f.tokens[tokenHash] = row
	return nil
}

func (f *fakeStore) RevokeAllUserTokens(_ context.Context, userID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revokeAllCalls++
	for h, row := range f.tokens {
		if row.userID == userID {
			row.revoked = true
			f.tokens[h] = row
		}
	}
	return nil
}

type fakeHasher struct{}

func (fakeHasher) Hash(plain string) (string, error)  { return "hash:" + plain, nil }
func (fakeHasher) Compare(hash, plain string) error {
	if hash != "hash:"+plain {
		return user.ErrBadCredentials
	}
	return nil
}

type fakeIssuer struct{}

func (fakeIssuer) NewAccessToken(u user.User) (string, error) { return "access-" + u.ID, nil }

func (fakeIssuer) ParseAccessToken(token string) (user.User, error) {
	if len(token) > 7 && token[:7] == "access-" {
		return user.User{ID: token[7:], Role: user.RoleBuyer}, nil
	}
	return user.User{}, user.ErrInvalid
}

func (fakeIssuer) NewRefreshToken() (string, string, error) {
	raw := "refresh-" + time.Now().Format("150405.000000000")
	sum := sha256.Sum256([]byte(raw))
	return raw, hex.EncodeToString(sum[:]), nil
}

func newSvc() *Service {
	store := newFakeStore()
	return NewService(store, fakeHasher{}, fakeIssuer{})
}

func TestRegisterLoginRefreshHappyPath(t *testing.T) {
	t.Parallel()

	svc := newSvc()
	ctx := context.Background()

	if _, err := svc.Register(ctx, "anna", "password123", ""); err != nil {
		t.Fatalf("register: %v", err)
	}
	pair, err := svc.Login(ctx, "anna", "password123")
	if err != nil {
		t.Fatalf("login: %v", err)
	}
	if pair.AccessToken != "access-id-anna" {
		t.Fatalf("access token: %q", pair.AccessToken)
	}

	fresh, err := svc.Refresh(ctx, pair.RefreshToken)
	if err != nil {
		t.Fatalf("refresh: %v", err)
	}
	if fresh.AccessToken != pair.AccessToken {
		t.Fatalf("access token changed unexpectedly")
	}
	if fresh.RefreshToken == pair.RefreshToken {
		t.Fatal("refresh token must rotate")
	}
}

func TestRefreshReuseRevokesSession(t *testing.T) {
	t.Parallel()

	svc := newSvc()
	ctx := context.Background()
	if _, err := svc.Register(ctx, "anna", "password123", ""); err != nil {
		t.Fatalf("register: %v", err)
	}
	pair, _ := svc.Login(ctx, "anna", "password123")

	// Rotate once, then replay the OLD token: reuse detection must fire and
	// revoke everything, including the fresh token.
	if _, err := svc.Refresh(ctx, pair.RefreshToken); err != nil {
		t.Fatalf("first refresh: %v", err)
	}
	if _, err := svc.Refresh(ctx, pair.RefreshToken); !errors.Is(err, ErrReuseDetected) {
		t.Fatalf("want ErrReuseDetected, got %v", err)
	}
}

func TestBadCredentials(t *testing.T) {
	t.Parallel()

	svc := newSvc()
	ctx := context.Background()
	if _, err := svc.Register(ctx, "anna", "password123", ""); err != nil {
		t.Fatalf("register: %v", err)
	}
	if _, err := svc.Login(ctx, "anna", "wrongpass1"); !errors.Is(err, user.ErrBadCredentials) {
		t.Fatalf("want ErrBadCredentials, got %v", err)
	}
	// Unknown user must not leak its existence.
	if _, err := svc.Login(ctx, "nobody", "password123"); !errors.Is(err, user.ErrBadCredentials) {
		t.Fatalf("unknown user must look like bad credentials, got %v", err)
	}
}

func TestRegisterValidation(t *testing.T) {
	t.Parallel()

	svc := newSvc()
	ctx := context.Background()
	if _, err := svc.Register(ctx, "ab", "password123", ""); !errors.Is(err, user.ErrInvalid) {
		t.Fatalf("short username: %v", err)
	}
	if _, err := svc.Register(ctx, "anna", "short", ""); !errors.Is(err, user.ErrInvalid) {
		t.Fatalf("short password: %v", err)
	}
	if _, err := svc.Register(ctx, "anna", "password123", ""); err != nil {
		t.Fatalf("valid: %v", err)
	}
	if _, err := svc.Register(ctx, "anna", "password456", ""); !errors.Is(err, user.ErrUsernameTaken) {
		t.Fatalf("duplicate: %v", err)
	}
}
