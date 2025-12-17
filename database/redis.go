package database

import (
	"bot/models"
	"bot/services"
	"context"
	"encoding/json"
	"time"

	"github.com/go-redis/redis/v8"
)

// RedisSessionStore implements services.SessionStore
type RedisSessionStore struct {
	client *redis.Client
	ttl    time.Duration
}

func NewRedisSessionStore(redisURL string, ttl time.Duration) (*RedisSessionStore, error) {
	opt, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, err
	}

	client := redis.NewClient(opt)
	
	// Verify connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	
	if err := client.Ping(ctx).Err(); err != nil {
		return nil, err
	}

	return &RedisSessionStore{
		client: client,
		ttl:    ttl,
	}, nil
}

func (r *RedisSessionStore) Get(key string) (models.SearchParams, bool) {
	ctx := context.Background()
	val, err := r.client.Get(ctx, "session:"+key).Result()
	if err == redis.Nil {
		return models.SearchParams{}, false
	} else if err != nil {
		// Log error in production
		return models.SearchParams{}, false
	}

	var params models.SearchParams
	if err := json.Unmarshal([]byte(val), &params); err != nil {
		return models.SearchParams{}, false
	}

	return params, true
}

func (r *RedisSessionStore) Set(key string, value models.SearchParams) {
	ctx := context.Background()
	data, err := json.Marshal(value)
	if err != nil {
		return
	}

	r.client.Set(ctx, "session:"+key, data, r.ttl)
}

func (r *RedisSessionStore) Delete(key string) {
	ctx := context.Background()
	r.client.Del(ctx, "session:"+key)
}

// Ensure interface compliance
var _ services.SessionStore = (*RedisSessionStore)(nil)
