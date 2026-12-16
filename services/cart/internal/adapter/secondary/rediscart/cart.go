// Package rediscart is the cart secondary adapter on Redis: one JSON
// document per session, key hm:cart:<session>.
package rediscart

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/someguy3021/hypermarket-platform/services/cart/internal/domain/cart"
	"github.com/someguy3021/hypermarket-platform/services/cart/internal/usecase/cartbasket"
)

// Repository implements cartbasket.Repository.
type Repository struct {
	client *redis.Client
	ttl    time.Duration
}

func New(client *redis.Client, ttl time.Duration) *Repository {
	return &Repository{client: client, ttl: ttl}
}

func key(sessionID string) string { return "hm:cart:" + sessionID }

func (r *Repository) Load(ctx context.Context, sessionID string) (cart.Cart, error) {
	raw, err := r.client.Get(ctx, key(sessionID)).Result()
	if err == redis.Nil {
		return cart.Cart{SessionID: sessionID}, nil // no cart yet — empty
	}
	if err != nil {
		return cart.Cart{}, fmt.Errorf("redis get: %w", err)
	}
	var c cart.Cart
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		// A corrupt document must not brick the session: treat as empty.
		return cart.Cart{SessionID: sessionID}, nil
	}
	c.SessionID = sessionID
	return c, nil
}

func (r *Repository) Save(ctx context.Context, c cart.Cart) error {
	// Marshal the whole document, not just Items: Load unmarshals back into
	// cart.Cart — a mismatched shape made every Load "corrupt" and empty.
	raw, err := json.Marshal(c)
	if err != nil {
		return fmt.Errorf("marshal cart: %w", err)
	}
	if err := r.client.Set(ctx, key(c.SessionID), raw, r.ttl).Err(); err != nil {
		return fmt.Errorf("redis set: %w", err)
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, sessionID string) error {
	if err := r.client.Del(ctx, key(sessionID)).Err(); err != nil {
		return fmt.Errorf("redis del: %w", err)
	}
	return nil
}

var _ cartbasket.Repository = (*Repository)(nil)
