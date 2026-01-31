package kc

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	// Default session configuration
	DefaultSessionDuration = 12 * time.Hour
	DefaultCleanupInterval = 30 * time.Minute

	// Error messages
	errSessionNotFound        = "session ID not found"
	errCannotUpdateTerminated = "cannot update terminated session"
	mcpSessionPrefix          = "kitemcp-"
)

// Session represents a single, long-lived user/client session.
type Session struct {
	ID          string
	Terminated  bool
	CreatedAt   time.Time
	ExpiresAt   time.Time
	Credentials *KiteCredentials // Holds the short-lived Kite credentials.
	OAuthData   any              // Holds temporary data for an in-progress OAuth flow.
}

// Persister is the interface for credential persistence.
// This allows the session manager to save credentials without importing the persistence package.
type Persister interface {
	Save(data *PersistedData) error
	Load() (*PersistedData, error)
}

// PersistedData mirrors persistence.PersistedData to avoid circular imports.
type PersistedData struct {
	Version     int                              `json:"version"`
	Credentials map[string]*PersistedCredential  `json:"credentials"`
	LastUpdated time.Time                        `json:"last_updated"`
}

// PersistedCredential mirrors persistence.PersistedCredential.
type PersistedCredential struct {
	UserID      string    `json:"user_id"`
	AccessToken string    `json:"access_token"`
	ExpiresAt   time.Time `json:"expires_at"`
	SavedAt     time.Time `json:"saved_at"`
}

// ExpiredCredentialInfo contains information about an expired credential for logging.
type ExpiredCredentialInfo struct {
	UserID    string
	ExpiredAt time.Time
}

// SessionManager manages all active sessions.
type SessionManager struct {
	sessions        map[string]*Session
	mu              sync.RWMutex
	sessionDuration time.Duration
	cleanupHooks    []CleanupHook
	cleanupContext  context.Context
	cleanupCancel   context.CancelFunc
	logger          *slog.Logger
	persister       Persister // Optional persistence manager
}

// CleanupHook is called when a session is terminated or expires.
type CleanupHook func(session *Session)

// NewSessionManager creates a new manager for MCP sessions.
func NewSessionManager(logger *slog.Logger) *SessionManager {
	ctx, cancel := context.WithCancel(context.Background())
	return &SessionManager{
		sessions:        make(map[string]*Session),
		sessionDuration: DefaultSessionDuration,
		cleanupHooks:    make([]CleanupHook, 0),
		cleanupContext:  ctx,
		cleanupCancel:   cancel,
		logger:          logger,
	}
}

// GenerateWithData creates a new session with a unique ID and optional initial data.
func (sm *SessionManager) GenerateWithData(initialData any) string {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	sessionID := mcpSessionPrefix + uuid.New().String()
	now := time.Now()
	expiresAt := now.Add(sm.sessionDuration)

	sm.sessions[sessionID] = &Session{
		ID:        sessionID,
		CreatedAt: now,
		ExpiresAt: expiresAt,
		OAuthData: initialData,
	}

	sm.logger.Info("Generated new session", "session_id", sessionID, "expires_at", expiresAt)
	return sessionID
}

// Generate creates a new session and satisfies the server.SessionIdManager interface.
func (sm *SessionManager) Generate() string {
	return sm.GenerateWithData(nil)
}

// GetOrCreate retrieves an existing session or creates a new one if the ID is not found.
// Expired sessions are automatically cleaned up and treated as not found.
func (sm *SessionManager) GetOrCreate(sessionID string) (*Session, bool, error) {
	if sessionID == "" {
		return nil, false, errors.New("session ID cannot be empty")
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()

	// Check for existing session
	session, exists := sm.sessions[sessionID]
	if exists {
		// On-demand expiry check - if expired, clean up and treat as not found
		if time.Now().After(session.ExpiresAt) {
			if !session.Terminated {
				session.Terminated = true
				for _, hook := range sm.cleanupHooks {
					hook(session)
				}
			}
			delete(sm.sessions, sessionID)
			// Fall through to create new session
		} else if session.Terminated {
			return nil, false, errors.New("session is terminated")
		} else {
			// Session is valid, return a copy to prevent external mutation
			return sm.copySession(session), false, nil
		}
	}

	// Create a new session if it doesn't exist
	sm.logger.Info("Creating new session for external ID", "session_id", sessionID)
	now := time.Now()
	expiresAt := now.Add(sm.sessionDuration)
	session = &Session{
		ID:        sessionID,
		CreatedAt: now,
		ExpiresAt: expiresAt,
	}
	sm.sessions[sessionID] = session

	return session, true, nil
}

// Terminate marks a session as terminated and runs cleanup hooks.
func (sm *SessionManager) Terminate(sessionID string) (bool, error) {
	if sessionID == "" {
		return false, errors.New("session ID cannot be empty")
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()

	session, exists := sm.sessions[sessionID]
	if !exists {
		return false, errors.New(errSessionNotFound)
	}

	if !session.Terminated {
		session.Terminated = true
		for _, hook := range sm.cleanupHooks {
			hook(session)
		}
	}
	delete(sm.sessions, sessionID)
	return true, nil
}

// Get retrieves a session by its ID.
// Returns a copy of the session to prevent external mutation.
func (sm *SessionManager) Get(sessionID string) (*Session, error) {
	if sessionID == "" {
		return nil, errors.New("session ID cannot be empty")
	}

	sm.mu.RLock()
	defer sm.mu.RUnlock()

	session, exists := sm.sessions[sessionID]
	if !exists {
		return nil, errors.New(errSessionNotFound)
	}

	// Return a copy to prevent external mutation
	return sm.copySession(session), nil
}

// UpdateCredentials updates the credentials of an existing session.
// This method modifies the session in-place, unlike Get which returns a copy.
// Credentials are persisted synchronously after update.
func (sm *SessionManager) UpdateCredentials(sessionID string, creds *KiteCredentials) error {
	if sessionID == "" {
		return errors.New("session ID cannot be empty")
	}

	sm.mu.Lock()
	session, exists := sm.sessions[sessionID]
	if !exists {
		sm.mu.Unlock()
		return errors.New(errSessionNotFound)
	}

	if session.Terminated {
		sm.mu.Unlock()
		return errors.New(errCannotUpdateTerminated)
	}

	session.Credentials = creds
	persister := sm.persister
	sm.mu.Unlock()

	// Persist credentials synchronously (outside lock)
	if persister != nil {
		if err := sm.SaveCredentials(); err != nil {
			// Log error but don't fail the update - persistence failure shouldn't block login
			sm.logger.Error("Failed to persist credentials after update", "error", err)
		}
	}

	return nil
}

// CleanupExpiredSessions removes expired sessions from memory.
func (sm *SessionManager) CleanupExpiredSessions() int {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	now := time.Now()
	cleaned := 0

	for sessionID, session := range sm.sessions {
		if now.After(session.ExpiresAt) {
			if !session.Terminated {
				session.Terminated = true
				for _, hook := range sm.cleanupHooks {
					hook(session)
				}
			}
			delete(sm.sessions, sessionID)
			cleaned++
		}
	}

	return cleaned
}

// AddCleanupHook adds a function to be called when sessions are terminated.
func (sm *SessionManager) AddCleanupHook(hook CleanupHook) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.cleanupHooks = append(sm.cleanupHooks, hook)
}

// StartCleanupRoutine starts a background goroutine to clean up expired sessions.
func (sm *SessionManager) StartCleanupRoutine(ctx context.Context) {
	go sm.cleanupRoutine(ctx)
}

// StopCleanupRoutine stops the background cleanup goroutine.
func (sm *SessionManager) StopCleanupRoutine() {
	if sm.cleanupCancel != nil {
		sm.cleanupCancel()
	}
}

func (sm *SessionManager) cleanupRoutine(ctx context.Context) {
	ticker := time.NewTicker(DefaultCleanupInterval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			sm.logger.Info("Session cleanup routine stopped")
			return
		case <-sm.cleanupContext.Done():
			sm.logger.Info("Session cleanup routine cancelled")
			return
		case <-ticker.C:
			cleaned := sm.CleanupExpiredSessions()
			if cleaned > 0 {
				sm.logger.Info("Cleaned up expired sessions", "count", cleaned)
			}
		}
	}
}

// Validate validates a session ID and returns its termination status.
// Expired sessions are automatically terminated and cleaned up.
func (sm *SessionManager) Validate(sessionID string) (bool, error) {
	if sessionID == "" {
		return true, errors.New("session ID cannot be empty")
	}

	sm.mu.Lock()
	defer sm.mu.Unlock()

	session, exists := sm.sessions[sessionID]
	if !exists {
		return true, errors.New(errSessionNotFound)
	}

	// If expired, terminate and clean up
	if time.Now().After(session.ExpiresAt) {
		if !session.Terminated {
			session.Terminated = true
			for _, hook := range sm.cleanupHooks {
				hook(session)
			}
		}
		delete(sm.sessions, sessionID)
		return true, nil
	}

	return session.Terminated, nil
}

// copySession creates a deep copy of a session to prevent external mutation.
// This ensures that returned sessions cannot be modified by callers.
func (sm *SessionManager) copySession(original *Session) *Session {
	copy := &Session{
		ID:         original.ID,
		Terminated: original.Terminated,
		CreatedAt:  original.CreatedAt,
		ExpiresAt:  original.ExpiresAt,
		OAuthData:  original.OAuthData, // Shallow copy - assuming immutable
	}

	// Deep copy credentials if present
	if original.Credentials != nil {
		copy.Credentials = &KiteCredentials{
			AccessToken: original.Credentials.AccessToken,
			UserID:      original.Credentials.UserID,
			ExpiresAt:   original.Credentials.ExpiresAt,
		}
	}

	return copy
}

// SetPersister sets the persistence manager for credential storage.
func (sm *SessionManager) SetPersister(p Persister) {
	sm.mu.Lock()
	defer sm.mu.Unlock()
	sm.persister = p
}

// SaveCredentials persists all valid credentials to disk.
// Uses the pattern: copy inside lock, persist outside lock to avoid blocking.
func (sm *SessionManager) SaveCredentials() error {
	sm.mu.RLock()
	data := sm.collectCredentials()
	persister := sm.persister
	sm.mu.RUnlock()

	if persister == nil {
		return nil
	}

	return persister.Save(data)
}

// collectCredentials gathers all valid credentials for persistence.
// Must be called with at least a read lock held.
func (sm *SessionManager) collectCredentials() *PersistedData {
	data := &PersistedData{
		Version:     1,
		Credentials: make(map[string]*PersistedCredential),
		LastUpdated: time.Now(),
	}

	for _, session := range sm.sessions {
		if session.Credentials != nil && session.Credentials.UserID != "" {
			// Only persist non-expired credentials
			if time.Now().Before(session.Credentials.ExpiresAt) {
				data.Credentials[session.Credentials.UserID] = &PersistedCredential{
					UserID:      session.Credentials.UserID,
					AccessToken: session.Credentials.AccessToken,
					ExpiresAt:   session.Credentials.ExpiresAt,
					SavedAt:     time.Now(),
				}
			}
		}
	}

	return data
}

// LoadCredentials restores credentials from disk.
// Returns a list of expired credentials for logging purposes.
func (sm *SessionManager) LoadCredentials() ([]ExpiredCredentialInfo, error) {
	sm.mu.Lock()
	persister := sm.persister
	sm.mu.Unlock()

	if persister == nil {
		return nil, nil
	}

	data, err := persister.Load()
	if err != nil {
		return nil, err
	}
	if data == nil {
		// No persisted data (first run)
		return nil, nil
	}

	var expired []ExpiredCredentialInfo
	now := time.Now()

	sm.mu.Lock()
	defer sm.mu.Unlock()

	for userID, cred := range data.Credentials {
		if now.After(cred.ExpiresAt) {
			expired = append(expired, ExpiredCredentialInfo{
				UserID:    userID,
				ExpiredAt: cred.ExpiresAt,
			})
			continue
		}

		// Store in a special "restored" session keyed by UserID
		// These will be associated with real sessions when users reconnect
		restoredSessionID := "restored:" + userID
		sm.sessions[restoredSessionID] = &Session{
			ID:        restoredSessionID,
			CreatedAt: cred.SavedAt,
			ExpiresAt: cred.ExpiresAt,
			Credentials: &KiteCredentials{
				UserID:      cred.UserID,
				AccessToken: cred.AccessToken,
				ExpiresAt:   cred.ExpiresAt,
			},
		}
		sm.logger.Info("Restored credentials for user", "user_id", userID, "expires_at", cred.ExpiresAt)
	}

	return expired, nil
}

// RestoreCredentialForUser associates persisted credentials with a new session.
// Called when a user reconnects and we have their credentials from a previous run.
// Returns true if credentials were restored.
func (sm *SessionManager) RestoreCredentialForUser(userID string, sessionID string) bool {
	sm.mu.Lock()
	defer sm.mu.Unlock()

	restoredSessionID := "restored:" + userID
	restoredSession, exists := sm.sessions[restoredSessionID]
	if !exists || restoredSession.Credentials == nil {
		return false
	}

	// Check if credentials are still valid
	if time.Now().After(restoredSession.Credentials.ExpiresAt) {
		delete(sm.sessions, restoredSessionID)
		return false
	}

	// Get or create the target session
	targetSession, exists := sm.sessions[sessionID]
	if !exists {
		now := time.Now()
		targetSession = &Session{
			ID:        sessionID,
			CreatedAt: now,
			ExpiresAt: now.Add(sm.sessionDuration),
		}
		sm.sessions[sessionID] = targetSession
	}

	// Transfer credentials to the real session
	targetSession.Credentials = restoredSession.Credentials

	// Remove the restored session placeholder
	delete(sm.sessions, restoredSessionID)

	sm.logger.Info("Restored credentials to session", "user_id", userID, "session_id", sessionID)
	return true
}

// GetRestoredUserIDs returns a list of user IDs with restored credentials.
// Useful for checking if a user can skip re-authentication.
func (sm *SessionManager) GetRestoredUserIDs() []string {
	sm.mu.RLock()
	defer sm.mu.RUnlock()

	var userIDs []string
	for sessionID, session := range sm.sessions {
		if len(sessionID) > 9 && sessionID[:9] == "restored:" {
			if session.Credentials != nil && time.Now().Before(session.Credentials.ExpiresAt) {
				userIDs = append(userIDs, session.Credentials.UserID)
			}
		}
	}
	return userIDs
}
