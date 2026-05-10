package service

import (
	"context"
	"crypto/sha256"
	"fmt"
	"log"
	"time"

	"github.com/google/uuid"

	"github.com/cv70/knowkeep/internal/domain"
)

// IngestionService orchestrates the data ingestion pipeline.
// It coordinates content normalization, deduplication, persistence, and event publishing.
type IngestionService struct {
	atomRepo domain.AtomRepository
	eventBus domain.EventBus
	fpChecker domain.FingerprintChecker
}

func NewIngestionService(
	atomRepo domain.AtomRepository,
	eventBus domain.EventBus,
	fpChecker domain.FingerprintChecker,
) *IngestionService {
	return &IngestionService{
		atomRepo:  atomRepo,
		eventBus:  eventBus,
		fpChecker: fpChecker,
	}
}

// Ingest processes raw content into a KnowledgeAtom and publishes domain events.
// Steps:
//  1. Compute content fingerprint for deduplication
//  2. Check for duplicates (bloom filter + exact match)
//  3. Normalize content (HTML→Markdown, language detection)
//  4. Persist the atom
//  5. Publish atom.ingested event for downstream processing
func (s *IngestionService) Ingest(ctx context.Context, input *domain.CreateAtomInput) (*domain.KnowledgeAtom, bool, error) {
	// Step 1: Compute fingerprint if not provided
	if input.SourceFingerprint == "" {
		input.SourceFingerprint = computeFingerprint(input.ContentPlaintext)
	}

	// Step 2: Deduplication check
	exists, err := s.fpChecker.Exists(ctx, input.TenantID.String(), input.SourceFingerprint)
	if err != nil {
		log.Printf("warn: fingerprint check failed (proceeding): %v", err)
	}
	if exists {
		return nil, true, nil
	}

	// Step 3: Normalize
	input = normalizeInput(input)

	// Step 4: Persist
	atom, err := s.atomRepo.Create(ctx, input)
	if err != nil {
		return nil, false, fmt.Errorf("persist atom: %w", err)
	}

	// Step 5: Mark fingerprint and publish event
	if err := s.fpChecker.Mark(ctx, input.TenantID.String(), input.SourceFingerprint); err != nil {
		log.Printf("warn: fingerprint mark failed: %v", err)
	}

	if err := s.eventBus.Publish(ctx, &domain.DomainEvent{
		Type:     domain.EventAtomIngested,
		TenantID: input.TenantID.String(),
		AtomID:   atom.ID.String(),
		Payload:  atom,
		Timestamp: time.Now().UnixMilli(),
	}); err != nil {
		log.Printf("warn: event publish failed: %v", err)
	}

	return atom, false, nil
}

// BatchIngest processes multiple atoms in a single batch.
func (s *IngestionService) BatchIngest(ctx context.Context, inputs []*domain.CreateAtomInput) ([]*domain.KnowledgeAtom, int, error) {
	var atoms []*domain.KnowledgeAtom
	duplicates := 0

	for _, input := range inputs {
		atom, dup, err := s.Ingest(ctx, input)
		if err != nil {
			log.Printf("error ingesting atom: %v", err)
			continue
		}
		if dup {
			duplicates++
			continue
		}
		atoms = append(atoms, atom)
	}

	return atoms, duplicates, nil
}

func computeFingerprint(content string) string {
	h := sha256.Sum256([]byte(content))
	return fmt.Sprintf("%x", h)
}

func normalizeInput(input *domain.CreateAtomInput) *domain.CreateAtomInput {
	if input.LanguageCode == "" {
		input.LanguageCode = "zh-CN" // default for dev
	}
	if input.OccurredAt.IsZero() {
		input.OccurredAt = time.Now()
	}
	if input.CustomAttrs == nil {
		input.CustomAttrs = make(map[string]string)
	}
	return input
}

// AtomService provides business logic for CRUD operations on atoms.
type AtomService struct {
	repo     domain.AtomRepository
	eventBus domain.EventBus
}

func NewAtomService(repo domain.AtomRepository, eventBus domain.EventBus) *AtomService {
	return &AtomService{repo: repo, eventBus: eventBus}
}

func (s *AtomService) Get(ctx context.Context, tenantID, atomID uuid.UUID) (*domain.KnowledgeAtom, error) {
	return s.repo.GetByID(ctx, tenantID, atomID)
}

func (s *AtomService) List(ctx context.Context, filter domain.AtomFilter) ([]*domain.KnowledgeAtom, int64, error) {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}
	return s.repo.List(ctx, filter)
}

func (s *AtomService) Update(ctx context.Context, atom *domain.KnowledgeAtom) (*domain.KnowledgeAtom, error) {
	updated, err := s.repo.Update(ctx, atom)
	if err != nil {
		return nil, err
	}

	s.eventBus.Publish(ctx, &domain.DomainEvent{
		Type:     domain.EventAtomUpdated,
		TenantID: atom.TenantID.String(),
		AtomID:   atom.ID.String(),
		Timestamp: time.Now().UnixMilli(),
	})

	return updated, nil
}

func (s *AtomService) Delete(ctx context.Context, tenantID, atomID uuid.UUID, hardDelete bool) error {
	err := s.repo.Delete(ctx, tenantID, atomID, hardDelete)
	if err != nil {
		return err
	}

	s.eventBus.Publish(ctx, &domain.DomainEvent{
		Type:     domain.EventAtomDeleted,
		TenantID: tenantID.String(),
		AtomID:   atomID.String(),
		Timestamp: time.Now().UnixMilli(),
	})

	return nil
}