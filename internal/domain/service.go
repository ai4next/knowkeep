package domain

// Event types emitted by the domain for asynchronous processing.
const (
	// EventAtomIngested is published when a new atom is ingested and persisted.
	EventAtomIngested = "atom.ingested"

	// EventAtomUpdated is published when an existing atom is modified.
	EventAtomUpdated = "atom.updated"

	// EventAtomDeleted is published when an atom is deleted.
	EventAtomDeleted = "atom.deleted"

	// EventGraphUpdated is published when the knowledge graph is updated.
	EventGraphUpdated = "graph.updated"

	// EventEmbeddingReady is published when embeddings are computed.
	EventEmbeddingReady = "embedding.ready"
)

// DomainEvent represents a business event in the system.
type DomainEvent struct {
	Type      string      `json:"type"`
	TenantID  string      `json:"tenant_id"`
	AtomID    string      `json:"atom_id,omitempty"`
	Payload   interface{} `json:"payload,omitempty"`
	Timestamp int64       `json:"timestamp"`
}

// EventBus defines the contract for publishing domain events.
// Implementations: NATS JetStream, in-memory (for testing).
type EventBus interface {
	// Publish sends an event to the message bus.
	Publish(ctx context.Context, event *DomainEvent) error

	// Subscribe registers a handler for a specific event type.
	Subscribe(eventType string, handler EventHandler) error
}

// EventHandler processes a single domain event.
type EventHandler func(ctx context.Context, event *DomainEvent) error

// FingerprintChecker checks for duplicate content ingestion.
type FingerprintChecker interface {
	// Exists returns true if the fingerprint was previously seen for this tenant.
	Exists(ctx context.Context, tenantID string, fingerprint string) (bool, error)

	// Mark records a fingerprint as seen.
	Mark(ctx context.Context, tenantID string, fingerprint string) error
}

// EmbeddingService computes vector embeddings for atom content.
type EmbeddingService interface {
	// EmbedText returns a vector embedding for the given text.
	EmbedText(ctx context.Context, text string, language string) ([]float32, error)

	// EmbedBatch returns embeddings for multiple texts.
	EmbedBatch(ctx context.Context, texts []string, language string) ([][]float32, error)
}