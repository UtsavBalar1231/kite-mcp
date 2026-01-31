package persistence

import (
	"log/slog"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExpandPath(t *testing.T) {
	home, err := os.UserHomeDir()
	require.NoError(t, err)

	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"tilde path", "~/test/file.enc", filepath.Join(home, "test/file.enc")},
		{"absolute path", "/tmp/test.enc", "/tmp/test.enc"},
		{"relative path", "test.enc", "test.enc"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := expandPath(tt.input)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestCryptoRoundTrip(t *testing.T) {
	machineID := "test-machine-id"
	plaintext := []byte(`{"version":1,"credentials":{},"last_updated":"2024-01-01T00:00:00Z"}`)

	// Generate salt and derive key
	salt, err := generateSalt()
	require.NoError(t, err)
	assert.Len(t, salt, saltLength)

	key := deriveKey(machineID, salt)
	assert.Len(t, key, argonKeyLength)

	// Encrypt
	nonce, ciphertext, err := encrypt(plaintext, key)
	require.NoError(t, err)
	assert.Len(t, nonce, nonceLength)
	assert.NotEqual(t, plaintext, ciphertext)

	// Decrypt
	decrypted, err := decrypt(nonce, ciphertext, key)
	require.NoError(t, err)
	assert.Equal(t, plaintext, decrypted)
}

func TestDecryptWrongKey(t *testing.T) {
	plaintext := []byte("secret data")

	salt, _ := generateSalt()
	key1 := deriveKey("machine-1", salt)
	key2 := deriveKey("machine-2", salt)

	nonce, ciphertext, err := encrypt(plaintext, key1)
	require.NoError(t, err)

	// Decryption with wrong key should fail
	_, err = decrypt(nonce, ciphertext, key2)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "decryption failed")
}

func TestPersistenceRoundTrip(t *testing.T) {
	// Create temp directory
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "test-creds.enc")

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))

	// Create manager
	mgr, err := New(Config{
		FilePath: filePath,
		Logger:   logger,
	})
	require.NoError(t, err)

	// Create test data
	now := time.Now().Truncate(time.Second)
	data := &PersistedData{
		Credentials: map[string]*PersistedCredential{
			"user123": {
				UserID:      "user123",
				AccessToken: "token-abc-123",
				ExpiresAt:   now.Add(24 * time.Hour),
				SavedAt:     now,
			},
			"user456": {
				UserID:      "user456",
				AccessToken: "token-def-456",
				ExpiresAt:   now.Add(12 * time.Hour),
				SavedAt:     now,
			},
		},
	}

	// Save
	err = mgr.Save(data)
	require.NoError(t, err)

	// Verify file exists with correct permissions
	info, err := os.Stat(filePath)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0600), info.Mode().Perm())

	// Load
	loaded, err := mgr.Load()
	require.NoError(t, err)
	require.NotNil(t, loaded)

	// Verify data
	assert.Equal(t, CurrentVersion, loaded.Version)
	assert.Len(t, loaded.Credentials, 2)

	cred1 := loaded.Credentials["user123"]
	require.NotNil(t, cred1)
	assert.Equal(t, "user123", cred1.UserID)
	assert.Equal(t, "token-abc-123", cred1.AccessToken)

	cred2 := loaded.Credentials["user456"]
	require.NotNil(t, cred2)
	assert.Equal(t, "user456", cred2.UserID)
	assert.Equal(t, "token-def-456", cred2.AccessToken)
}

func TestLoadNonExistent(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "nonexistent.enc")

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	mgr, err := New(Config{FilePath: filePath, Logger: logger})
	require.NoError(t, err)

	// Load from non-existent file should return nil, nil
	data, err := mgr.Load()
	assert.NoError(t, err)
	assert.Nil(t, data)
}

func TestLoadCorruptFile(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "corrupt.enc")

	// Write invalid JSON
	err := os.WriteFile(filePath, []byte("not valid json"), 0600)
	require.NoError(t, err)

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	mgr, err := New(Config{FilePath: filePath, Logger: logger})
	require.NoError(t, err)

	_, err = mgr.Load()
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "corrupt")
}

func TestDirectoryCreation(t *testing.T) {
	tmpDir := t.TempDir()
	nestedPath := filepath.Join(tmpDir, "deep", "nested", "dir", "creds.enc")

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	mgr, err := New(Config{FilePath: nestedPath, Logger: logger})
	require.NoError(t, err)

	data := &PersistedData{Credentials: make(map[string]*PersistedCredential)}
	err = mgr.Save(data)
	require.NoError(t, err)

	// Verify nested directories were created
	_, err = os.Stat(filepath.Dir(nestedPath))
	assert.NoError(t, err)
}

func TestAtomicWrite(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "atomic.txt")

	data := []byte("test data for atomic write")
	err := atomicWrite(filePath, data, 0600)
	require.NoError(t, err)

	// Verify file contents
	read, err := os.ReadFile(filePath)
	require.NoError(t, err)
	assert.Equal(t, data, read)

	// Verify no temp files left behind
	entries, err := os.ReadDir(tmpDir)
	require.NoError(t, err)
	assert.Len(t, entries, 1) // Only the target file
}

func TestGetMachineID(t *testing.T) {
	id, err := GetMachineID()
	require.NoError(t, err)
	assert.NotEmpty(t, id)

	// Should be consistent across calls
	id2, err := GetMachineID()
	require.NoError(t, err)
	assert.Equal(t, id, id2)
}

func TestNewManagerValidation(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))

	// Missing file path
	_, err := New(Config{Logger: logger})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "file path")

	// Missing logger
	_, err = New(Config{FilePath: "/tmp/test.enc"})
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "logger")
}
