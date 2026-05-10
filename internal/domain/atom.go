// Package domain contains the core business entities for KnowKeep.
package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

// AtomType represents the type of a knowledge atom.
type AtomType string

const (
	AtomTypeChatMessage    AtomType = "chat_message"
	AtomTypeBookmark       AtomType = "bookmark"
	AtomTypeNote           AtomType = "note"
	AtomTypeDocument       AtomType = "document"
	AtomTypeAudioTranscript AtomType = "audio_transcript"
	AtomTypeWebClipping    AtomType = "web_clipping"
	AtomTypeEmail          AtomType = "email"
	AtomTypeCalendarEvent  AtomType = "calendar_event"
	AtomTypeCodeSnippet    AtomType = "code_snippet"
	AtomTypeImage          AtomType = "image"
)

// AtomState represents the lifecycle state of a knowledge atom.
type AtomState string

const (
	AtomStatePending    AtomState = "pending"
	AtomStateProcessing AtomState = "processing"
	AtomStateActive     AtomState = "active"
	AtomStateArchived   AtomState = "archived"
	AtomStateDeleted    AtomState = "deleted"
)

// KnowledgeAtom is the core domain entity — a single unit of knowledge.
// Every piece of information ingested into KnowKeep becomes a KnowledgeAtom.
type KnowledgeAtom struct {
	ID          uuid.UUID `json:"id"`
	TenantID    uuid.UUID `json:"tenant_id"`
	UserID      uuid.UUID `json:"user_id"`
	AtomType    AtomType  `json:"atom_type"`
	State       AtomState `json:"state"`

	Title             string `json:"title"`
	ContentMarkdown   string `json:"content_markdown"`
	ContentPlaintext  string `json:"content_plaintext"`
	LanguageCode      string `json:"language_code"`

	SourceConnectorID string `json:"source_connector_id"`
	SourceURI         string `json:"source_uri"`
	SourceFingerprint string `json:"source_fingerprint"`

	OccurredAt  time.Time `json:"occurred_at"`
	IngestedAt  time.Time `json:"ingested_at"`
	UpdatedAt   time.Time `json:"updated_at"`

	TagIDs        []uuid.UUID       `json:"tag_ids,omitempty"`
	CollectionIDs []uuid.UUID       `json:"collection_ids,omitempty"`
	CustomAttrs   map[string]string `json:"custom_attrs,omitempty"`

	Version int64 `json:"version"`
}

// Tag is a label that can be attached to atoms for organization.
type Tag struct {
	ID        uuid.UUID `json:"id"`
	TenantID  uuid.UUID `json:"tenant_id"`
	Name      string    `json:"name"`
	Color     string    `json:"color"`
	CreatedAt time.Time `json:"created_at"`
}

// Collection is a group of atoms (like a folder/playlist).
type Collection struct {
	ID          uuid.UUID  `json:"id"`
	TenantID    uuid.UUID  `json:"tenant_id"`
	Name        string     `json:"name"`
	Description string     `json:"description"`
	ParentID    *uuid.UUID `json:"parent_id,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

// ConnectorConfig holds the configuration for an external data source connector.
type ConnectorConfig struct {
	ID            string    `json:"id"`
	TenantID      uuid.UUID `json:"tenant_id"`
	Name          string    `json:"name"`
	ConnectorType string    `json:"connector_type"`
	Config        []byte    `json:"config"`
	IsActive      bool      `json:"is_active"`
	LastSyncAt    *time.Time `json:"last_sync_at,omitempty"`
}

// CreateAtomInput is the input for creating a new KnowledgeAtom.
type CreateAtomInput struct {
	TenantID   uuid.UUID `json:"tenant_id"`
	UserID     uuid.UUID `json:"user_id"`
	AtomType   AtomType  `json:"atom_type"`

	Title            string `json:"title"`
	ContentMarkdown  string `json:"content_markdown"`
	ContentPlaintext string `json:"content_plaintext"`
	LanguageCode     string `json:"language_code"`

	SourceConnectorID string    `json:"source_connector_id"`
	SourceURI         string    `json:"source_uri"`
	SourceFingerprint string    `json:"source_fingerprint"`
	OccurredAt        time.Time `json:"occurred_at"`

	TagIDs      []uuid.UUID       `json:"tag_ids,omitempty"`
	CustomAttrs map[string]string `json:"custom_attrs,omitempty"`
}

// AtomFilter contains all possible filter criteria for listing atoms.
type AtomFilter struct {
	TenantID  uuid.UUID
	UserID    *uuid.UUID
	AtomType  *AtomType
	State     *AtomState
	StartTime *time.Time
	EndTime   *time.Time
	TagIDs    []uuid.UUID
	Limit     int
	Offset    int
}

// SearchResult represents a single result in search responses.
type SearchResult struct {
	Atom        KnowledgeAtom        `json:"atom"`
	Score       float64              `json:"score"`
	Snippet     string               `json:"snippet"`
	SourceScores map[string]float64  `json:"source_scores,omitempty"`
}

// SearchFilter contains search-specific filter criteria.
type SearchFilter struct {
	TenantID   uuid.UUID
	Query      string
	UserID     *uuid.UUID
	AtomType   *AtomType
	StartTime  *time.Time
	EndTime    *time.Time
	TagIDs     []uuid.UUID
	EntityIDs  []string
	SearchMode SearchMode
	Limit      int
	Offset     int
}

// Sentinel errors for domain-level failure cases.
var (
	ErrNotFound = errors.New("resource not found")
	ErrConflict = errors.New("version conflict or duplicate")
	ErrInvalidInput = errors.New("invalid input")
)

// SearchMode selects the retrieval strategy.
type SearchMode string

const (
	SearchModeHybrid   SearchMode = "hybrid"
	SearchModeFulltext SearchMode = "fulltext"
	SearchModeVector   SearchMode = "vector"
	SearchModeGraph    SearchMode = "graph"
)