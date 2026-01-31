package persistence

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Config holds configuration for the persistence manager.
type Config struct {
	FilePath string       // Path to credential file (tilde-expanded)
	Logger   *slog.Logger // Logger for warnings and errors
}

// Manager handles encrypted credential persistence.
type Manager struct {
	filePath  string
	machineID string
	logger    *slog.Logger
}

// New creates a new persistence manager.
// Returns an error if machine ID cannot be determined.
func New(cfg Config) (*Manager, error) {
	if cfg.FilePath == "" {
		return nil, errors.New("file path is required")
	}
	if cfg.Logger == nil {
		return nil, errors.New("logger is required")
	}

	// Expand tilde in path
	expandedPath, err := expandPath(cfg.FilePath)
	if err != nil {
		return nil, fmt.Errorf("failed to expand path: %w", err)
	}

	// Get machine ID for encryption key derivation
	machineID, err := GetMachineID()
	if err != nil {
		return nil, fmt.Errorf("failed to get machine ID: %w", err)
	}

	// Log warning if using fallback machine ID
	if IsFallbackID() {
		cfg.Logger.Warn("Using fallback machine ID (hostname+username) - credential portability may vary")
	}

	return &Manager{
		filePath:  expandedPath,
		machineID: machineID,
		logger:    cfg.Logger,
	}, nil
}

// Save persists credentials to the encrypted file.
// Creates the directory if it doesn't exist.
// Uses atomic write (temp file + rename) to prevent corruption.
func (m *Manager) Save(data *PersistedData) error {
	if data == nil {
		return errors.New("data is nil")
	}

	// Ensure directory exists
	dir := filepath.Dir(m.filePath)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("failed to create directory: %w", err)
	}

	// Serialize the data
	data.Version = CurrentVersion
	data.LastUpdated = time.Now()
	plaintext, err := json.Marshal(data)
	if err != nil {
		return fmt.Errorf("failed to marshal data: %w", err)
	}

	// Generate salt and derive key
	salt, err := generateSalt()
	if err != nil {
		return fmt.Errorf("failed to generate salt: %w", err)
	}
	key := deriveKey(m.machineID, salt)

	// Encrypt the data
	nonce, ciphertext, err := encrypt(plaintext, key)
	if err != nil {
		return fmt.Errorf("failed to encrypt: %w", err)
	}

	// Create the encrypted file structure
	encFile := EncryptedFile{
		Version:    CurrentVersion,
		Salt:       salt,
		Nonce:      nonce,
		Ciphertext: ciphertext,
	}

	// Serialize the encrypted file
	fileData, err := json.Marshal(encFile)
	if err != nil {
		return fmt.Errorf("failed to marshal encrypted file: %w", err)
	}

	// Atomic write: write to temp file, then rename
	if err := atomicWrite(m.filePath, fileData, 0600); err != nil {
		return fmt.Errorf("failed to write file: %w", err)
	}

	m.logger.Debug("Saved credentials", "path", m.filePath, "credentials_count", len(data.Credentials))
	return nil
}

// Load reads and decrypts credentials from the file.
// Returns nil, nil if the file doesn't exist (first run).
// Returns an error for corruption or decryption failures.
func (m *Manager) Load() (*PersistedData, error) {
	// Read the file
	fileData, err := os.ReadFile(m.filePath)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			// File doesn't exist - first run, not an error
			return nil, nil
		}
		return nil, fmt.Errorf("failed to read file: %w", err)
	}

	// Parse the encrypted file structure
	var encFile EncryptedFile
	if err := json.Unmarshal(fileData, &encFile); err != nil {
		return nil, fmt.Errorf("failed to parse encrypted file (corrupt?): %w", err)
	}

	// Derive the key from stored salt
	key := deriveKey(m.machineID, encFile.Salt)

	// Decrypt the data
	plaintext, err := decrypt(encFile.Nonce, encFile.Ciphertext, key)
	if err != nil {
		return nil, fmt.Errorf("failed to decrypt (wrong machine?): %w", err)
	}

	// Parse the decrypted data
	var data PersistedData
	if err := json.Unmarshal(plaintext, &data); err != nil {
		return nil, fmt.Errorf("failed to parse decrypted data: %w", err)
	}

	m.logger.Debug("Loaded credentials", "path", m.filePath, "credentials_count", len(data.Credentials))
	return &data, nil
}

// expandPath expands ~ to the user's home directory.
func expandPath(path string) (string, error) {
	if !strings.HasPrefix(path, "~") {
		return path, nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("failed to get home directory: %w", err)
	}

	return filepath.Join(home, path[1:]), nil
}

// atomicWrite writes data to a file atomically using temp file + rename.
// This prevents corruption if the process is interrupted during write.
func atomicWrite(path string, data []byte, perm os.FileMode) error {
	// Create temp file in the same directory (for atomic rename)
	dir := filepath.Dir(path)
	tmpFile, err := os.CreateTemp(dir, ".kite-mcp-*.tmp")
	if err != nil {
		return fmt.Errorf("failed to create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()

	// Clean up temp file on any error
	success := false
	defer func() {
		if !success {
			_ = os.Remove(tmpPath) // Best effort cleanup
		}
	}()

	// Write data to temp file
	if _, err := tmpFile.Write(data); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to write temp file: %w", err)
	}

	// Sync to ensure data is on disk before rename
	if err := tmpFile.Sync(); err != nil {
		_ = tmpFile.Close()
		return fmt.Errorf("failed to sync temp file: %w", err)
	}

	if err := tmpFile.Close(); err != nil {
		return fmt.Errorf("failed to close temp file: %w", err)
	}

	// Set permissions before rename (may fail on some filesystems, best effort)
	_ = os.Chmod(tmpPath, perm)

	// Atomic rename
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("failed to rename temp file: %w", err)
	}

	success = true
	return nil
}
