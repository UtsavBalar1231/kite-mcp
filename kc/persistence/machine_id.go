package persistence

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/user"

	"github.com/denisbrodbeck/machineid"
)

// GetMachineID returns a stable machine identifier for key derivation.
// The ID is bound to this specific machine, preventing credential files
// from being decrypted on different machines.
//
// Fallback chain:
// 1. machineid.ProtectedID("kite-mcp") - preferred, uses OS-level machine ID
// 2. hostname + username hash - fallback if library fails
func GetMachineID() (string, error) {
	// Try the preferred method first: OS-level protected machine ID
	id, err := machineid.ProtectedID("kite-mcp")
	if err == nil && id != "" {
		return id, nil
	}

	// Fallback: combine hostname and username
	return getFallbackMachineID()
}

// getFallbackMachineID creates a machine ID from hostname and username.
// This is less reliable than the OS machine ID but works as a fallback.
func getFallbackMachineID() (string, error) {
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "unknown-host"
	}

	var username string
	if u, err := user.Current(); err == nil {
		username = u.Username
	} else {
		username = "unknown-user"
	}

	// Hash the combination to create a consistent-length ID
	combined := fmt.Sprintf("kite-mcp:%s:%s", hostname, username)
	hash := sha256.Sum256([]byte(combined))
	return hex.EncodeToString(hash[:]), nil
}

// IsFallbackID checks if the current machine ID is using the fallback method.
// Useful for logging warnings when the preferred method isn't available.
func IsFallbackID() bool {
	_, err := machineid.ProtectedID("kite-mcp")
	return err != nil
}
