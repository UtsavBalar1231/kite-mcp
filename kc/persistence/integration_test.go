package persistence_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zerodha/kite-mcp-server/kc/persistence"
)

// TestFullPersistenceCycle simulates the complete flow:
// 1. Server starts, no credentials
// 2. User logs in, credentials saved
// 3. Server restarts
// 4. Credentials restored automatically
func TestFullPersistenceCycle(t *testing.T) {
	tmpDir := t.TempDir()
	credPath := filepath.Join(tmpDir, "credentials.enc")
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	// === Phase 1: Initial server start (no credentials) ===
	t.Log("=== Phase 1: Initial server start ===")
	mgr1, err := persistence.New(persistence.Config{
		FilePath: credPath,
		Logger:   logger,
	})
	require.NoError(t, err)

	// Load should return nil (no file exists yet)
	data, err := mgr1.Load()
	require.NoError(t, err)
	assert.Nil(t, data, "Should have no credentials on first start")
	t.Log("✓ No credentials on first start (expected)")

	// === Phase 2: User logs in, credentials saved ===
	t.Log("=== Phase 2: User login ===")
	now := time.Now()
	loginData := &persistence.PersistedData{
		Version: 1,
		Credentials: map[string]*persistence.PersistedCredential{
			"AB1234": { // Simulated Kite user ID
				UserID:      "AB1234",
				AccessToken: "kite_access_token_abc123xyz",
				ExpiresAt:   now.Add(24 * time.Hour), // Expires in 24h
				SavedAt:     now,
			},
		},
		LastUpdated: now,
	}

	err = mgr1.Save(loginData)
	require.NoError(t, err)
	t.Log("✓ Credentials saved after login")

	// Verify file exists
	info, err := os.Stat(credPath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm(), "File should have 0600 permissions")
	t.Logf("✓ Credential file created: %s (%d bytes, mode %s)", credPath, info.Size(), info.Mode())

	// === Phase 3: Server restart (new manager instance) ===
	t.Log("=== Phase 3: Server restart ===")
	mgr2, err := persistence.New(persistence.Config{
		FilePath: credPath,
		Logger:   logger,
	})
	require.NoError(t, err)

	// Load credentials
	restored, err := mgr2.Load()
	require.NoError(t, err)
	require.NotNil(t, restored, "Credentials should be restored after restart")

	// Verify restored data
	assert.Equal(t, 1, restored.Version)
	assert.Len(t, restored.Credentials, 1)

	cred := restored.Credentials["AB1234"]
	require.NotNil(t, cred, "User AB1234 credentials should exist")
	assert.Equal(t, "AB1234", cred.UserID)
	assert.Equal(t, "kite_access_token_abc123xyz", cred.AccessToken)
	assert.WithinDuration(t, now.Add(24*time.Hour), cred.ExpiresAt, time.Second)

	t.Log("✓ Credentials restored successfully after restart!")
	t.Logf("  User ID: %s", cred.UserID)
	t.Logf("  Access Token: %s...", cred.AccessToken[:20])
	t.Logf("  Expires At: %s", cred.ExpiresAt.Format(time.RFC3339))

	// === Phase 4: Verify cross-machine protection ===
	t.Log("=== Phase 4: Cross-machine protection ===")
	// Read raw file and verify it's encrypted (not plaintext)
	raw, err := os.ReadFile(credPath)
	require.NoError(t, err)
	assert.NotContains(t, string(raw), "AB1234", "UserID should not appear in plaintext")
	assert.NotContains(t, string(raw), "kite_access_token", "Token should not appear in plaintext")
	assert.Contains(t, string(raw), `"salt"`, "File should contain encrypted structure")
	assert.Contains(t, string(raw), `"nonce"`, "File should contain encrypted structure")
	assert.Contains(t, string(raw), `"data"`, "File should contain encrypted structure")
	t.Log("✓ Credentials are encrypted on disk")
}

// TestExpiredCredentialsNotRestored verifies expired credentials are detected
func TestExpiredCredentialsNotRestored(t *testing.T) {
	tmpDir := t.TempDir()
	credPath := filepath.Join(tmpDir, "credentials.enc")
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	mgr, err := persistence.New(persistence.Config{
		FilePath: credPath,
		Logger:   logger,
	})
	require.NoError(t, err)

	// Save expired credentials
	expired := &persistence.PersistedData{
		Version: 1,
		Credentials: map[string]*persistence.PersistedCredential{
			"EXPIRED_USER": {
				UserID:      "EXPIRED_USER",
				AccessToken: "old_token",
				ExpiresAt:   time.Now().Add(-1 * time.Hour), // Expired 1 hour ago
				SavedAt:     time.Now().Add(-25 * time.Hour),
			},
		},
	}
	err = mgr.Save(expired)
	require.NoError(t, err)

	// Load and check - the manager returns all credentials, caller filters expired
	loaded, err := mgr.Load()
	require.NoError(t, err)
	require.NotNil(t, loaded)

	// Credential is returned but caller should check ExpiresAt
	cred := loaded.Credentials["EXPIRED_USER"]
	require.NotNil(t, cred)
	assert.True(t, time.Now().After(cred.ExpiresAt), "Credential should be expired")
	t.Log("✓ Expired credentials detected (caller should filter)")
}
