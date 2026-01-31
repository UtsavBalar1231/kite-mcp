// Package persistence provides encrypted credential storage for Kite access tokens.
// Credentials survive server restarts, eliminating re-authentication after each restart.
package persistence

import "time"

// PersistedCredential represents a single user's credentials.
// Keyed by UserID (not session ID) since session IDs are regenerated on restart.
type PersistedCredential struct {
	UserID      string    `json:"user_id"`
	AccessToken string    `json:"access_token"`
	ExpiresAt   time.Time `json:"expires_at"`
	SavedAt     time.Time `json:"saved_at"`
}

// PersistedData is the complete file format (before encryption).
// Version field enables future schema migrations.
type PersistedData struct {
	Version     int                              `json:"version"`
	Credentials map[string]*PersistedCredential  `json:"credentials"` // keyed by UserID
	LastUpdated time.Time                        `json:"last_updated"`
}

// EncryptedFile is the on-disk format after encryption.
type EncryptedFile struct {
	Version    int    `json:"v"`      // Format version
	Salt       []byte `json:"salt"`   // Argon2id salt (16 bytes)
	Nonce      []byte `json:"nonce"`  // AES-GCM nonce (12 bytes)
	Ciphertext []byte `json:"data"`   // Encrypted PersistedData
}

// ExpiredInfo contains information about an expired credential for logging.
type ExpiredInfo struct {
	UserID    string
	ExpiredAt time.Time
}

// CurrentVersion is the current schema version for persistence files.
const CurrentVersion = 1
