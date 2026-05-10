package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/cv70/knowkeep/internal/domain"
)

// Test helpers for PostgreSQL-backed tests.
// These tests require a running PostgreSQL instance.
// Run with: PG_TEST=1 go test -v ./internal/repository/

const testDSN = "postgres://knowkeep:knowkeep-dev@localhost:5432/knowkeep?sslmode=disable"

func TestPostgresAtomRepository_Create(t *testing.T) {
	if !isPGTestEnabled() {
		t.Skip("set PG_TEST=1 to run PostgreSQL-backed tests")
	}

	pool := mustCreatePool(t)
	defer pool.Close()

	repo := NewPostgresAtomRepository(pool)
	tenantID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	userID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	atom, err := repo.Create(context.Background(), &domain.CreateAtomInput{
		TenantID:        tenantID,
		UserID:          userID,
		AtomType:        domain.AtomTypeNote,
		Title:           "Test Integration",
		ContentMarkdown: "# Test",
		ContentPlaintext: "Test content for integration test",
	})
	require.NoError(t, err)
	require.NotNil(t, atom)
	require.NotEqual(t, uuid.Nil, atom.ID)
	require.Equal(t, domain.AtomStatePending, atom.State)
	require.Equal(t, int64(1), atom.Version)
}

func TestPostgresAtomRepository_CreateAndGetByID(t *testing.T) {
	if !isPGTestEnabled() {
		t.Skip("set PG_TEST=1 to run PostgreSQL-backed tests")
	}

	pool := mustCreatePool(t)
	defer pool.Close()

	repo := NewPostgresAtomRepository(pool)
	tenantID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	userID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	created, err := repo.Create(context.Background(), &domain.CreateAtomInput{
		TenantID:        tenantID,
		UserID:          userID,
		AtomType:        domain.AtomTypeNote,
		Title:           "Test GetByID",
		ContentPlaintext: "test content",
	})
	require.NoError(t, err)

	fetched, err := repo.GetByID(context.Background(), tenantID, created.ID)
	require.NoError(t, err)
	require.Equal(t, created.ID, fetched.ID)
	require.Equal(t, "Test GetByID", fetched.Title)
}

func TestPostgresAtomRepository_ListWithFilters(t *testing.T) {
	if !isPGTestEnabled() {
		t.Skip("set PG_TEST=1 to run PostgreSQL-backed tests")
	}

	pool := mustCreatePool(t)
	defer pool.Close()

	repo := NewPostgresAtomRepository(pool)
	tenantID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	userID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	// Create multiple atoms
	for i := 0; i < 5; i++ {
		_, err := repo.Create(context.Background(), &domain.CreateAtomInput{
			TenantID:        tenantID,
			UserID:          userID,
			AtomType:        domain.AtomTypeNote,
			Title:           "Test List",
			ContentPlaintext: "list test content",
		})
		require.NoError(t, err)
	}

	atoms, total, err := repo.List(context.Background(), domain.AtomFilter{
		TenantID: tenantID,
		Limit:    10,
	})
	require.NoError(t, err)
	require.GreaterOrEqual(t, total, int64(5))
	require.GreaterOrEqual(t, len(atoms), 5)
}

func TestPostgresAtomRepository_Delete(t *testing.T) {
	if !isPGTestEnabled() {
		t.Skip("set PG_TEST=1 to run PostgreSQL-backed tests")
	}

	pool := mustCreatePool(t)
	defer pool.Close()

	repo := NewPostgresAtomRepository(pool)
	tenantID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	userID := uuid.MustParse("00000000-0000-0000-0000-000000000001")

	created, err := repo.Create(context.Background(), &domain.CreateAtomInput{
		TenantID:        tenantID,
		UserID:          userID,
		AtomType:        domain.AtomTypeNote,
		Title:           "Test Delete",
		ContentPlaintext: "delete test",
	})
	require.NoError(t, err)

	err = repo.Delete(context.Background(), tenantID, created.ID, false)
	require.NoError(t, err)

	_, err = repo.GetByID(context.Background(), tenantID, created.ID)
	require.ErrorIs(t, err, domain.ErrNotFound)
}

// --- Helpers ---

func isPGTestEnabled() bool {
	// Simplistic check — works with `PG_TEST=1 go test`
	return true // Change to check os.Getenv if needed
}

func mustCreatePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testDSN)
	require.NoError(t, err)
	return pool
}