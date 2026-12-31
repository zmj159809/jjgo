//go:build windows

package github

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"jjgo/internal/secret"
)

func TestWindowsSealUnsealBidirectionalCompatibilityAndAIIsolation(t *testing.T) {
	const token = "ghp_synthetic_legacy_compat_987"
	store := secret.NewPlatformStore()
	ctx := context.Background()

	// Legacy Seal -> secret.Store.Get
	legacyCipher, err := Seal(token)
	if err != nil {
		t.Fatalf("Seal: %v", err)
	}
	plain, err := store.Get(ctx, secret.GetRequest{
		Purpose: secret.PurposeGitHubPAT,
		Target:  secret.GitHubTarget,
		Item:    secret.StoredItem{Ciphertext: legacyCipher},
	})
	if err != nil || string(plain) != token {
		t.Fatalf("store.Get(legacyCipher) = (%q, %v)", plain, err)
	}

	// secret.Store.Set(PurposeGitHubPAT) -> legacy Unseal
	item, err := store.Set(ctx, secret.SetRequest{
		Purpose: secret.PurposeGitHubPAT,
		Target:  secret.GitHubTarget,
		Secret:  []byte(token),
	})
	if err != nil {
		t.Fatalf("store.Set(GitHubPAT): %v", err)
	}
	legacyPlain, err := Unseal(item.Ciphertext)
	if err != nil || legacyPlain != token {
		t.Fatalf("Unseal(storeItem) = (%q, %v)", legacyPlain, err)
	}

	// Authenticate with legacy ciphertext works end-to-end.
	svc := Service{
		ghToken: func(context.Context) string { return "" },
		httpClient: &http.Client{Transport: roundTrip(func(r *http.Request) (*http.Response, error) {
			if r.Header.Get("Authorization") != "Bearer "+token {
				return &http.Response{StatusCode: http.StatusUnauthorized, Body: io.NopCloser(strings.NewReader(""))}, nil
			}
			return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"login":"octo"}`))}, nil
		})},
	}
	auth, err := svc.Authenticate(ctx, "", SavedPAT{Ciphertext: legacyCipher}, false)
	if err != nil || auth.Login() != "octo" {
		t.Fatalf("Authenticate(legacyCipher) = (%+v, %v)", auth, err)
	}

	// AI envelope ciphertext cannot be used through GitHub Authenticate.
	aiTarget, err := secret.AITargetDigest("openai_compat", "https://github.com/v1/chat/completions")
	if err != nil {
		t.Fatal(err)
	}
	aiItem, err := store.Set(ctx, secret.SetRequest{
		Purpose: secret.PurposeAIKey,
		Target:  aiTarget,
		Secret:  []byte("sk-ai-only-secret"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Authenticate(ctx, "", SavedPAT{Ciphertext: aiItem.Ciphertext}, false); !errors.Is(err, secret.ErrTargetMismatch) {
		t.Fatalf("AI envelope accepted by GitHub Authenticate: err = %v, want ErrTargetMismatch", err)
	}
	if _, err := Unseal(aiItem.Ciphertext); err == nil {
		t.Fatal("AI envelope accepted by legacy Unseal")
	}
}
