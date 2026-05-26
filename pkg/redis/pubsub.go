package redis

import (
	"context"

	"github.com/redis/go-redis/v9"
)

type RedisPubSub struct {
	client *redis.Client
}

type Message struct {
	Channel string
	Payload string
}

func NewPubSub(client *redis.Client) *RedisPubSub {
	return &RedisPubSub{client: client}
}

func (p *RedisPubSub) Publish(ctx context.Context, channel string, message interface{}) error {
	return p.client.Publish(ctx, channel, message).Err()
}

func (p *RedisPubSub) Subscribe(ctx context.Context, channels ...string) <-chan Message {
	pubsub := p.client.Subscribe(ctx, channels...)
	ch := make(chan Message)

	go func() {
		defer func() {
			_ = pubsub.Close()
		}()
		defer close(ch)
		for msg := range pubsub.Channel() {
			ch <- Message{
				Channel: msg.Channel,
				Payload: msg.Payload,
			}
		}
	}()

	return ch
}

func (p *RedisPubSub) Close() error {
	return p.client.Close()
}
