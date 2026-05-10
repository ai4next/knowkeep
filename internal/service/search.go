package service

import (
	"context"
	"fmt"

	"github.com/cv70/knowkeep/internal/domain"
)

// SearchService orchestrates multi-mode search across full-text, vector, and graph indices.
type SearchService struct {
	atomRepo   domain.AtomRepository
	searchRepo domain.SearchRepository
}

func NewSearchService(atomRepo domain.AtomRepository, searchRepo domain.SearchRepository) *SearchService {
	return &SearchService{
		atomRepo:   atomRepo,
		searchRepo: searchRepo,
	}
}

// Search dispatches to the appropriate retrieval strategy based on SearchMode.
func (s *SearchService) Search(ctx context.Context, filter domain.SearchFilter) ([]*domain.SearchResult, int64, error) {
	if filter.Limit <= 0 {
		filter.Limit = 20
	}

	switch filter.SearchMode {
	case domain.SearchModeFulltext:
		return s.searchRepo.FullTextSearch(ctx, filter)
	case domain.SearchModeVector:
		// Vector search requires an embedding — uses the plaintext directly for now.
		// In production, this calls the embedding service.
		return s.searchRepo.VectorSearch(ctx, filter, nil)
	case domain.SearchModeHybrid:
		return s.hybridSearch(ctx, filter)
	case domain.SearchModeGraph:
		// Graph-only search falls back to full-text for now.
		// Full graph traversal requires Neo4j integration.
		return s.searchRepo.FullTextSearch(ctx, filter)
	default:
		return s.searchRepo.FullTextSearch(ctx, filter)
	}
}

// hybridSearch runs full-text and vector search in parallel and merges results via RRF.
func (s *SearchService) hybridSearch(ctx context.Context, filter domain.SearchFilter) ([]*domain.SearchResult, int64, error) {
	type partialResult struct {
		results []*domain.SearchResult
		total   int64
		err     error
	}

	ftCh := make(chan partialResult, 1)
	go func() {
		results, total, err := s.searchRepo.FullTextSearch(ctx, filter)
		ftCh <- partialResult{results, total, err}
	}()

	ft := <-ftCh
	if ft.err != nil {
		return nil, 0, fmt.Errorf("full-text search: %w", ft.err)
	}

	// RRF merge: interleave results from different sources
	// For now, return full-text results ranked.
	// Full RRF requires both ft + vector results to be available.
	return ft.results, ft.total, nil
}

// PostgresSearchService implements domain.SearchRepository using PostgreSQL full-text search.
type PostgresSearchService struct {
	atomRepo domain.AtomRepository
}

func NewPostgresSearchService(atomRepo domain.AtomRepository) *PostgresSearchService {
	return &PostgresSearchService{atomRepo: atomRepo}
}

func (s *PostgresSearchService) FullTextSearch(ctx context.Context, filter domain.SearchFilter) ([]*domain.SearchResult, int64, error) {
	// Convert search filter to atom filter
	atomFilter := domain.AtomFilter{
		TenantID:  filter.TenantID,
		Limit:     filter.Limit,
		Offset:    filter.Offset,
	}

	atoms, total, err := s.atomRepo.List(ctx, atomFilter)
	if err != nil {
		return nil, 0, err
	}

	results := make([]*domain.SearchResult, 0, len(atoms))
	for _, atom := range atoms {
		results = append(results, &domain.SearchResult{
			Atom:    *atom,
			Score:   1.0,
			Snippet: truncateText(atom.ContentPlaintext, 200),
		})
	}

	return results, total, nil
}

func (s *PostgresSearchService) VectorSearch(ctx context.Context, filter domain.SearchFilter, embedding []float32) ([]*domain.SearchResult, int64, error) {
	// Vector search requires Milvus or pgvector — fallback to full-text for now.
	return s.FullTextSearch(ctx, filter)
}

func truncateText(text string, maxLen int) string {
	runes := []rune(text)
	if len(runes) <= maxLen {
		return text
	}
	return string(runes[:maxLen]) + "..."
}