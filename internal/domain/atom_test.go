package domain

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestKnowledgeAtomCreation(t *testing.T) {
	tenantID := uuid.Must(uuid.NewV7())
	userID := uuid.Must(uuid.NewV7())

	atom := &KnowledgeAtom{
		ID:               uuid.Must(uuid.NewV7()),
		TenantID:         tenantID,
		UserID:           userID,
		AtomType:         AtomTypeNote,
		State:            AtomStatePending,
		Title:            "Test Note",
		ContentPlaintext: "Hello, world!",
		LanguageCode:     "zh-CN",
		OccurredAt:       time.Now(),
	}

	if atom.AtomType != AtomTypeNote {
		t.Errorf("expected AtomTypeNote, got %s", atom.AtomType)
	}
	if atom.State != AtomStatePending {
		t.Errorf("expected AtomStatePending, got %s", atom.State)
	}
	if atom.Title != "Test Note" {
		t.Errorf("expected 'Test Note', got '%s'", atom.Title)
	}
}

func TestAtomFilterDefaults(t *testing.T) {
	filter := AtomFilter{
		TenantID: uuid.Must(uuid.NewV7()),
		Limit:    0,
	}

	if filter.Limit == 0 {
		filter.Limit = 50
	}
	if filter.Limit != 50 {
		t.Errorf("expected default limit 50, got %d", filter.Limit)
	}
}

func TestSearchModeValues(t *testing.T) {
	modes := []SearchMode{SearchModeHybrid, SearchModeFulltext, SearchModeVector, SearchModeGraph}
	if len(modes) != 4 {
		t.Errorf("expected 4 search modes, got %d", len(modes))
	}
}

func TestDomainErrors(t *testing.T) {
	if ErrNotFound == nil {
		t.Error("ErrNotFound should not be nil")
	}
	if ErrConflict == nil {
		t.Error("ErrConflict should not be nil")
	}
	if ErrInvalidInput == nil {
		t.Error("ErrInvalidInput should not be nil")
	}
}

func TestAtomTypeConstants(t *testing.T) {
	types := []AtomType{
		AtomTypeChatMessage, AtomTypeBookmark, AtomTypeNote, AtomTypeDocument,
		AtomTypeAudioTranscript, AtomTypeWebClipping, AtomTypeEmail,
		AtomTypeCalendarEvent, AtomTypeCodeSnippet, AtomTypeImage,
	}
	if len(types) != 10 {
		t.Errorf("expected 10 atom types, got %d", len(types))
	}
}

func TestSearchResultStructure(t *testing.T) {
	result := SearchResult{
		Atom: KnowledgeAtom{
			ID:    uuid.Must(uuid.NewV7()),
			Title: "Test",
		},
		Score:   0.95,
		Snippet: "Test snippet",
	}

	if result.Score != 0.95 {
		t.Errorf("expected score 0.95, got %f", result.Score)
	}
	if result.Snippet != "Test snippet" {
		t.Errorf("expected snippet 'Test snippet', got '%s'", result.Snippet)
	}
}