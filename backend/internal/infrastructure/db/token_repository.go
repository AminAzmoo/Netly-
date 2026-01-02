package db

import (
	"context"
	"time"

	"github.com/netly/backend/internal/core/ports"
	"github.com/netly/backend/internal/domain"
	"gorm.io/gorm"
)

type TokenRepository struct {
	db *gorm.DB
}

func NewTokenRepository(db *gorm.DB) ports.TokenRepository {
	return &TokenRepository{
		db: db,
	}
}

func (r *TokenRepository) Create(ctx context.Context, token *domain.InstallToken) error {
	return r.db.WithContext(ctx).Create(token).Error
}

func (r *TokenRepository) GetByHash(ctx context.Context, hash string) (*domain.InstallToken, error) {
	var token domain.InstallToken
	err := r.db.WithContext(ctx).Where("token_hash = ?", hash).First(&token).Error
	if err != nil {
		return nil, err
	}
	return &token, nil
}

func (r *TokenRepository) MarkAsUsed(ctx context.Context, id string) error {
	return r.db.WithContext(ctx).Model(&domain.InstallToken{}).Where("id = ?", id).Update("used", true).Error
}

func (r *TokenRepository) DeleteExpired(ctx context.Context, before time.Time) error {
	return r.db.WithContext(ctx).Where("expires_at < ?", before).Delete(&domain.InstallToken{}).Error
}
