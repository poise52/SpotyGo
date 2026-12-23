package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTokenStoreLifecycleAndPermissions(t *testing.T) {
	store := &TokenStore{path: filepath.Join(t.TempDir(), "oauth_token.json")}

	empty, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if empty != (OAuthToken{}) {
		t.Fatalf("expected zero token, got %+v", empty)
	}

	tok := OAuthToken{
		ClientID:     "cid",
		AccessToken:  "access",
		RefreshToken: "refresh",
		ExpiresAt:    123456,
		UserID:       "user1",
		DisplayName:  "Alice",
		IsPremium:    true,
	}
	if err := store.Save(tok); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(store.path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("expected 0600 permissions, got %o", info.Mode().Perm())
	}

	loaded, err := store.Load()
	if err != nil || loaded != tok {
		t.Fatalf("unexpected loaded token: err=%v loaded=%+v", err, loaded)
	}

	if err := store.Clear(); err != nil {
		t.Fatal(err)
	}
	if err := store.Clear(); err != nil {
		t.Fatalf("clearing missing token should succeed: %v", err)
	}
	after, err := store.Load()
	if err != nil || after != (OAuthToken{}) {
		t.Fatalf("expected cleared token, got err=%v tok=%+v", err, after)
	}
}
