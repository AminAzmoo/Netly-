package services

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/netly/backend/internal/config"
	"github.com/netly/backend/internal/core/ports"
	"github.com/netly/backend/internal/domain"
	"github.com/netly/backend/pkg/utils/crypto"
)

type TokenService struct {
	tokenRepo ports.TokenRepository
	nodeRepo  ports.NodeRepository
	config    *config.Config
}

func NewTokenService(
	tokenRepo ports.TokenRepository,
	nodeRepo ports.NodeRepository,
	config *config.Config,
) ports.TokenService {
	return &TokenService{
		tokenRepo: tokenRepo,
		nodeRepo:  nodeRepo,
		config:    config,
	}
}

func (s *TokenService) GenerateTokenForNode(ctx context.Context, nodeID uint) (string, string, error) {
	// Verify node exists
	_, err := s.nodeRepo.GetByID(ctx, nodeID)
	if err != nil {
		return "", "", err
	}

	// Generate secure token
	token, err := crypto.GenerateSecureToken()
	if err != nil {
		return "", "", err
	}

	// Hash token
	tokenHash := crypto.HashToken(token)

	// Create token record
	installToken := &domain.InstallToken{
		ID:        uuid.New().String(),
		TokenHash: tokenHash,
		NodeID:    nodeID,
		Used:      false,
		ExpiresAt: time.Now().Add(2 * time.Hour),
	}

	if err := s.tokenRepo.Create(ctx, installToken); err != nil {
		return "", "", err
	}

	// Generate install command
	publicURL := s.config.Security.PublicURL
	if publicURL == "" {
		// Fallback to config host:port if publicURL is not set
		publicURL = fmt.Sprintf("http://%s:%d", s.config.Server.Host, s.config.Server.Port)
	}

	// The install command uses the token to authenticate and register the agent
	cmd := fmt.Sprintf("curl -sSL %s/api/v1/install?token=%s | sudo bash", publicURL, token)

	return token, cmd, nil
}

func (s *TokenService) ValidateAndConsume(ctx context.Context, token string) (*domain.Node, error) {
	tokenHash := crypto.HashToken(token)

	installToken, err := s.tokenRepo.GetByHash(ctx, tokenHash)
	if err != nil {
		return nil, errors.New("invalid token")
	}

	if installToken.Used {
		return nil, errors.New("token already used")
	}

	if time.Now().After(installToken.ExpiresAt) {
		return nil, errors.New("token expired")
	}

	// Mark as used
	if err := s.tokenRepo.MarkAsUsed(ctx, installToken.ID); err != nil {
		return nil, err
	}

	// Return associated node
	return s.nodeRepo.GetByID(ctx, installToken.NodeID)
}

func (s *TokenService) CleanupExpiredTokens(ctx context.Context) error {
	// Deletes tokens expired > 1 hour ago
	return s.tokenRepo.DeleteExpired(ctx, time.Now().Add(-1*time.Hour))
}
