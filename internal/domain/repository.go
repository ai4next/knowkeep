package domain

import (
	"context"

	"github.com/google/uuid"
)

// AtomRepository defines the persistence contract for KnowledgeAtom entities.
// Implementations: PostgreSQL, memory (for testing).
type AtomRepository interface {
	// Create persists a new KnowledgeAtom.
	Create(ctx context.Context, input *CreateAtomInput) (*KnowledgeAtom, error)

	// GetByID retrieves a single atom by its ID within a tenant.
	GetByID(ctx context.Context, tenantID, atomID uuid.UUID) (*KnowledgeAtom, error)

	// List returns atoms matching the given filter, with pagination.
	List(ctx context.Context, filter AtomFilter) ([]*KnowledgeAtom, int64, error)

	// Update applies partial updates to an existing atom.
	// The version field is used for optimistic concurrency control.
	Update(ctx context.Context, atom *KnowledgeAtom) (*KnowledgeAtom, error)

	// Delete soft-deletes an atom (sets state to DELETED).
	// If hardDelete is true, removes the row entirely.
	Delete(ctx context.Context, tenantID, atomID uuid.UUID, hardDelete bool) error

	// BatchCreate creates multiple atoms in a single transaction.
	BatchCreate(ctx context.Context, inputs []*CreateAtomInput) ([]*KnowledgeAtom, []int, error)
}

// SearchRepository defines the contract for search operations.
type SearchRepository interface {
	// FullTextSearch performs full-text search on atom content.
	FullTextSearch(ctx context.Context, filter SearchFilter) ([]*SearchResult, int64, error)

	// VectorSearch performs vector similarity search.
	// Requires pre-computed embeddings stored alongside atoms.
	VectorSearch(ctx context.Context, filter SearchFilter, embedding []float32) ([]*SearchResult, int64, error)
}

// TagRepository defines the contract for tag persistence.
type TagRepository interface {
	Create(ctx context.Context, tag *Tag) (*Tag, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]*Tag, error)
	Delete(ctx context.Context, tenantID, tagID uuid.UUID) error
}

// CollectionRepository defines the contract for collection persistence.
type CollectionRepository interface {
	Create(ctx context.Context, col *Collection) (*Collection, error)
	List(ctx context.Context, tenantID uuid.UUID) ([]*Collection, error)
	AddAtom(ctx context.Context, collectionID, atomID uuid.UUID, position int) error
	RemoveAtom(ctx context.Context, collectionID, atomID uuid.UUID) error
	Delete(ctx context.Context, tenantID, collectionID uuid.UUID) error
}

// UnitOfWork provides transactional consistency across repositories.
// All operations within a UnitOfWork commit or roll back together.
type UnitOfWork interface {
	Atoms() AtomRepository
	Tags() TagRepository
	Collections() CollectionRepository
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// UnitOfWorkFactory creates new UnitOfWork instances bound to a transaction.
type UnitOfWorkFactory interface {
	Begin(ctx context.Context) (UnitOfWork, error)
}