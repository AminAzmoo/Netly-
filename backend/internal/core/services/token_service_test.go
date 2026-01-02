package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/netly/backend/internal/config"
	"github.com/netly/backend/internal/domain"
	"github.com/netly/backend/pkg/utils/crypto"
)

// --- Mocks ---

type MockTokenRepository struct {
	tokens map[string]*domain.InstallToken
}

func NewMockTokenRepository() *MockTokenRepository {
	return &MockTokenRepository{
		tokens: make(map[string]*domain.InstallToken),
	}
}

func (m *MockTokenRepository) Create(ctx context.Context, token *domain.InstallToken) error {
	m.tokens[token.TokenHash] = token
	return nil
}

func (m *MockTokenRepository) GetByHash(ctx context.Context, hash string) (*domain.InstallToken, error) {
	if token, ok := m.tokens[hash]; ok {
		return token, nil
	}
	return nil, errors.New("not found")
}

func (m *MockTokenRepository) MarkAsUsed(ctx context.Context, id string) error {
	for _, token := range m.tokens {
		if token.ID == id {
			token.Used = true
			return nil
		}
	}
	return errors.New("not found")
}

func (m *MockTokenRepository) DeleteExpired(ctx context.Context, before time.Time) error {
	for k, v := range m.tokens {
		if v.ExpiresAt.Before(before) {
			delete(m.tokens, k)
		}
	}
	return nil
}

type MockNodeRepository struct {
	nodes map[uint]*domain.Node
}

func NewMockNodeRepository() *MockNodeRepository {
	return &MockNodeRepository{
		nodes: make(map[uint]*domain.Node),
	}
}

func (m *MockNodeRepository) Create(ctx context.Context, node *domain.Node) error {
	m.nodes[node.ID] = node
	return nil
}

func (m *MockNodeRepository) GetByID(ctx context.Context, id uint) (*domain.Node, error) {
	if node, ok := m.nodes[id]; ok {
		return node, nil
	}
	return nil, errors.New("not found")
}

// Implement other methods of NodeRepository with empty/panic bodies as they are not needed for TokenService tests
func (m *MockNodeRepository) GetByIP(ctx context.Context, ip string) (*domain.Node, error) { return nil, nil }
func (m *MockNodeRepository) GetByIPWithDeleted(ctx context.Context, ip string) (*domain.Node, error) {
	return nil, nil
}
func (m *MockNodeRepository) GetAll(ctx context.Context) ([]domain.Node, error)      { return nil, nil }
func (m *MockNodeRepository) Update(ctx context.Context, node *domain.Node) error    { return nil }
func (m *MockNodeRepository) UpdateStatus(ctx context.Context, id uint, status string) error {
	return nil
}
func (m *MockNodeRepository) UpdateLastLog(ctx context.Context, id uint, log string) error {
	return nil
}
func (m *MockNodeRepository) Restore(ctx context.Context, node *domain.Node) error { return nil }
func (m *MockNodeRepository) Delete(ctx context.Context, id uint) error            { return nil }

// --- Tests ---

func TestGenerateTokenForNode(t *testing.T) {
	mockTokenRepo := NewMockTokenRepository()
	mockNodeRepo := NewMockNodeRepository()
	cfg := &config.Config{
		Server: config.ServerConfig{Host: "localhost", Port: 8080},
		Security: config.SecurityConfig{PublicURL: "http://example.com"},
	}

	service := NewTokenService(mockTokenRepo, mockNodeRepo, cfg)
	ctx := context.Background()

	// Setup: Create a node
	node := &domain.Node{ID: 1, Name: "Test Node"}
	mockNodeRepo.Create(ctx, node)

	// Test Generation
	token, cmd, err := service.GenerateTokenForNode(ctx, 1)
	if err != nil {
		t.Fatalf("GenerateTokenForNode failed: %v", err)
	}

	if token == "" {
		t.Error("Token should not be empty")
	}

	if cmd == "" {
		t.Error("Command should not be empty")
	}

	// Verify token is stored hashed
	hash := crypto.HashToken(token)
	storedToken, err := mockTokenRepo.GetByHash(ctx, hash)
	if err != nil {
		t.Fatalf("Token not found in repo: %v", err)
	}

	if storedToken.NodeID != 1 {
		t.Errorf("Stored token has wrong NodeID: got %d, want 1", storedToken.NodeID)
	}

	if storedToken.Used {
		t.Error("New token should not be marked as used")
	}
}

func TestValidateAndConsume(t *testing.T) {
	mockTokenRepo := NewMockTokenRepository()
	mockNodeRepo := NewMockNodeRepository()
	cfg := &config.Config{}

	service := NewTokenService(mockTokenRepo, mockNodeRepo, cfg)
	ctx := context.Background()

	// Setup: Create a node
	node := &domain.Node{ID: 1, Name: "Test Node"}
	mockNodeRepo.Create(ctx, node)

	// Generate a token
	token, _, _ := service.GenerateTokenForNode(ctx, 1)

	// Test 1: Valid Consumption
	retrievedNode, err := service.ValidateAndConsume(ctx, token)
	if err != nil {
		t.Fatalf("ValidateAndConsume failed: %v", err)
	}
	if retrievedNode.ID != 1 {
		t.Errorf("Wrong node returned: got %d, want 1", retrievedNode.ID)
	}

	// Test 2: Re-use (should fail)
	_, err = service.ValidateAndConsume(ctx, token)
	if err == nil {
		t.Error("Re-using token should fail")
	}
	if err.Error() != "token already used" {
		t.Errorf("Expected 'token already used' error, got: %v", err)
	}

	// Test 3: Invalid Token
	_, err = service.ValidateAndConsume(ctx, "invalid-token")
	if err == nil {
		t.Error("Invalid token should fail")
	}
}

func TestTokenExpiration(t *testing.T) {
	mockTokenRepo := NewMockTokenRepository()
	mockNodeRepo := NewMockNodeRepository()
	cfg := &config.Config{}

	service := NewTokenService(mockTokenRepo, mockNodeRepo, cfg)
	ctx := context.Background()

	// Setup: Create a node and manually insert an expired token
	node := &domain.Node{ID: 1}
	mockNodeRepo.Create(ctx, node)

	tokenRaw := "node-expiredtoken"
	hash := crypto.HashToken(tokenRaw)
	expiredToken := &domain.InstallToken{
		ID:        "expired-id",
		TokenHash: hash,
		NodeID:    1,
		ExpiresAt: time.Now().Add(-1 * time.Hour), // Expired 1 hour ago
	}
	mockTokenRepo.Create(ctx, expiredToken)

	// Test Consumption of expired token
	_, err := service.ValidateAndConsume(ctx, tokenRaw)
	if err == nil {
		t.Error("Expired token should fail validation")
	}
	if err.Error() != "token expired" {
		t.Errorf("Expected 'token expired' error, got: %v", err)
	}
}

func TestCleanupExpiredTokens(t *testing.T) {
	mockTokenRepo := NewMockTokenRepository()
	mockNodeRepo := NewMockNodeRepository()
	cfg := &config.Config{}

	service := NewTokenService(mockTokenRepo, mockNodeRepo, cfg)
	ctx := context.Background()

	// Insert tokens
	// 1. Expired long ago (should be deleted)
	mockTokenRepo.Create(ctx, &domain.InstallToken{
		ID:        "expired-long-ago",
		TokenHash: "hash1",
		ExpiresAt: time.Now().Add(-24 * time.Hour),
	})

	// 2. Just expired (might not be deleted if cleanup threshold is e.g. 1 hour)
	// The service logic is: DeleteExpired(ctx, time.Now().Add(-1*time.Hour))
	// So things expired > 1 hour ago are deleted.
	
	// This one expired 2 hours ago -> should be deleted
	mockTokenRepo.Create(ctx, &domain.InstallToken{
		ID:        "expired-2h-ago",
		TokenHash: "hash2",
		ExpiresAt: time.Now().Add(-2 * time.Hour),
	})

	// 3. Valid token (should keep)
	mockTokenRepo.Create(ctx, &domain.InstallToken{
		ID:        "valid",
		TokenHash: "hash3",
		ExpiresAt: time.Now().Add(1 * time.Hour),
	})

	// Run Cleanup
	err := service.CleanupExpiredTokens(ctx)
	if err != nil {
		t.Fatalf("Cleanup failed: %v", err)
	}

	// Verify
	// Check if expired-long-ago is gone
	// Since MockTokenRepository.GetByHash uses hash, let's verify by iterating map or assuming DeleteExpired works as implemented in mock.
	// In mock: DeleteExpired deletes if ExpiresAt < before.
	// Service calls DeleteExpired with time.Now() - 1h.
	
	if _, ok := mockTokenRepo.tokens["hash1"]; ok {
		t.Error("Token expired 24h ago should be deleted")
	}
	if _, ok := mockTokenRepo.tokens["hash2"]; ok {
		t.Error("Token expired 2h ago should be deleted")
	}
	if _, ok := mockTokenRepo.tokens["hash3"]; !ok {
		t.Error("Valid token should not be deleted")
	}
}
