package repository

import (
	"context"
	"encoding/json"
	"log"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/cv70/knowkeep/internal/domain"
)

const (
	streamName  = "knowkeep"
	consumerName = "ingestion-worker"
)

// NATSEventBus implements domain.EventBus using NATS JetStream.
// Supports at-least-once delivery, persistent streams, and horizontal scaling
// via consumer groups.
type NATSEventBus struct {
	conn   *nats.Conn
	js     jetstream.JetStream
	stream jetstream.Stream
}

func NewNATSEventBus(url string) (*NATSEventBus, error) {
	conn, err := nats.Connect(url,
		nats.RetryOnFailedConnect(true),
		nats.MaxReconnects(10),
		nats.ReconnectWait(2*time.Second),
	)
	if err != nil {
		return nil, err
	}

	js, err := jetstream.New(conn)
	if err != nil {
		return nil, err
	}

	// Create or load the stream
	stream, err := js.CreateOrUpdateStream(context.Background(), jetstream.StreamConfig{
		Name:        streamName,
		Description: "KnowKeep domain events",
		Subjects:    []string{"atom.>", "graph.>", "embedding.>"},
		Retention:   jetstream.LimitsPolicy,
		MaxAge:      72 * time.Hour,
		MaxMsgs:     100_000,
		Storage:     jetstream.FileStorage,
		Duplicates:  2 * time.Minute,
	})
	if err != nil {
		return nil, err
	}

	log.Printf("NATS JetStream connected, stream %q ready", streamName)
	return &NATSEventBus{conn: conn, js: js, stream: stream}, nil
}

func (n *NATSEventBus) Publish(ctx context.Context, event *domain.DomainEvent) error {
	data, err := json.Marshal(event)
	if err != nil {
		return err
	}

	_, err = n.js.Publish(ctx, event.Type, data)
	return err
}

func (n *NATSEventBus) Subscribe(eventType string, handler domain.EventHandler) error {
	_, err := n.stream.CreateOrUpdateConsumer(context.Background(), jetstream.ConsumerConfig{
		Name:        consumerName + "-" + eventType,
		Description: "Handler for " + eventType,
		FilterSubject: eventType,
		DeliverPolicy: jetstream.DeliverAllPolicy,
		AckPolicy:     jetstream.AckExplicitPolicy,
		MaxDeliver:    3,
		MaxAckPending: 100,
	})
	if err != nil {
		return err
	}

	// Start consuming in background
	cons, err := n.stream.CreateOrUpdateConsumer(context.Background(), jetstream.ConsumerConfig{
		Name:        consumerName + "-worker-" + eventType,
		FilterSubject: eventType,
		DeliverPolicy: jetstream.DeliverNewPolicy,
		AckPolicy:     jetstream.AckExplicitPolicy,
		MaxDeliver:    3,
		MaxAckPending: 100,
	})
	if err != nil {
		return err
	}

	go func() {
		for {
			batch, err := cons.Fetch(10, jetstream.FetchMaxWait(5*time.Second))
			if err != nil {
				continue
			}
			for msg := range batch.Messages() {
				var event domain.DomainEvent
				if err := json.Unmarshal(msg.Data(), &event); err != nil {
					msg.Nak()
					continue
				}
				if err := handler(context.Background(), &event); err != nil {
					msg.Nak()
					continue
				}
				msg.Ack()
			}
		}
	}()

	return nil
}

func (n *NATSEventBus) Close() {
	n.conn.Close()
}