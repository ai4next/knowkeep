package repository

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/cv70/knowkeep/internal/domain"
)

// PostgresAtomRepository implements domain.AtomRepository using PostgreSQL.
type PostgresAtomRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresAtomRepository(pool *pgxpool.Pool) *PostgresAtomRepository {
	return &PostgresAtomRepository{pool: pool}
}

const createAtomSQL = `
INSERT INTO knowledge_atoms (
    atom_id, tenant_id, user_id, atom_type, state,
    title, content_markdown, content_plaintext, language_code,
    source_connector_id, source_uri, source_fingerprint,
    occurred_at, ingested_at, updated_at,
    custom_attrs, version
) VALUES (
    $1, $2, $3, $4, 'pending',
    $5, $6, $7, $8,
    $9, $10, $11,
    $12, now(), now(),
    $13, 1
)
RETURNING atom_id, ingested_at, updated_at, version, state`

func (r *PostgresAtomRepository) Create(ctx context.Context, input *domain.CreateAtomInput) (*domain.KnowledgeAtom, error) {
	atomID := uuid.Must(uuid.NewV7())

	customAttrs := input.CustomAttrs
	if customAttrs == nil {
		customAttrs = map[string]string{}
	}

	occurredAt := input.OccurredAt
	if occurredAt.IsZero() {
		occurredAt = time.Now()
	}

	row := r.pool.QueryRow(ctx, createAtomSQL,
		atomID, input.TenantID, input.UserID, string(input.AtomType),
		input.Title, input.ContentMarkdown, input.ContentPlaintext, input.LanguageCode,
		input.SourceConnectorID, input.SourceURI, input.SourceFingerprint,
		occurredAt, customAttrs,
	)

	atom := &domain.KnowledgeAtom{
		ID:                atomID,
		TenantID:          input.TenantID,
		UserID:            input.UserID,
		AtomType:          input.AtomType,
		Title:             input.Title,
		ContentMarkdown:   input.ContentMarkdown,
		ContentPlaintext:  input.ContentPlaintext,
		LanguageCode:      input.LanguageCode,
		SourceConnectorID: input.SourceConnectorID,
		SourceURI:         input.SourceURI,
		SourceFingerprint: input.SourceFingerprint,
		OccurredAt:        occurredAt,
		TagIDs:            input.TagIDs,
		CustomAttrs:       customAttrs,
	}

	if err := row.Scan(&atom.ID, &atom.IngestedAt, &atom.UpdatedAt, &atom.Version, &atom.State); err != nil {
		return nil, err
	}

	return atom, nil
}

const getAtomSQL = `
SELECT atom_id, tenant_id, user_id, atom_type, state,
       title, content_markdown, content_plaintext, language_code,
       source_connector_id, source_uri, source_fingerprint,
       occurred_at, ingested_at, updated_at,
       custom_attrs, version
FROM knowledge_atoms
WHERE atom_id = $1 AND tenant_id = $2 AND state != 'deleted'`

func (r *PostgresAtomRepository) GetByID(ctx context.Context, tenantID, atomID uuid.UUID) (*domain.KnowledgeAtom, error) {
	row := r.pool.QueryRow(ctx, getAtomSQL, atomID, tenantID)

	atom := &domain.KnowledgeAtom{}
	err := row.Scan(
		&atom.ID, &atom.TenantID, &atom.UserID, &atom.AtomType, &atom.State,
		&atom.Title, &atom.ContentMarkdown, &atom.ContentPlaintext, &atom.LanguageCode,
		&atom.SourceConnectorID, &atom.SourceURI, &atom.SourceFingerprint,
		&atom.OccurredAt, &atom.IngestedAt, &atom.UpdatedAt,
		&atom.CustomAttrs, &atom.Version,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	return atom, err
}

const listAtomsSQL = `
SELECT atom_id, tenant_id, user_id, atom_type, state,
       title, content_markdown, content_plaintext, language_code,
       source_connector_id, source_uri, source_fingerprint,
       occurred_at, ingested_at, updated_at,
       custom_attrs, version,
       COUNT(*) OVER() AS total_count
FROM knowledge_atoms
WHERE tenant_id = $1 AND state != 'deleted'
  AND ($2::uuid IS NULL OR user_id = $2)
  AND ($3::text IS NULL OR atom_type = $3)
  AND ($4::text IS NULL OR state = $4)
  AND ($5::timestamptz IS NULL OR occurred_at >= $5)
  AND ($6::timestamptz IS NULL OR occurred_at <= $6)
ORDER BY occurred_at DESC
LIMIT $7 OFFSET $8`

func (r *PostgresAtomRepository) List(ctx context.Context, filter domain.AtomFilter) ([]*domain.KnowledgeAtom, int64, error) {
	if filter.Limit <= 0 {
		filter.Limit = 50
	}

	rows, err := r.pool.Query(ctx, listAtomsSQL,
		filter.TenantID,
		nullUUID(filter.UserID),
		nullAtomType(filter.AtomType),
		nullAtomState(filter.State),
		nullTime(filter.StartTime),
		nullTime(filter.EndTime),
		filter.Limit, filter.Offset,
	)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var total int64
	atoms := make([]*domain.KnowledgeAtom, 0)
	for rows.Next() {
		atom := &domain.KnowledgeAtom{}
		if err := rows.Scan(
			&atom.ID, &atom.TenantID, &atom.UserID, &atom.AtomType, &atom.State,
			&atom.Title, &atom.ContentMarkdown, &atom.ContentPlaintext, &atom.LanguageCode,
			&atom.SourceConnectorID, &atom.SourceURI, &atom.SourceFingerprint,
			&atom.OccurredAt, &atom.IngestedAt, &atom.UpdatedAt,
			&atom.CustomAttrs, &atom.Version, &total,
		); err != nil {
			return nil, 0, err
		}
		atoms = append(atoms, atom)
	}

	return atoms, total, rows.Err()
}

const updateAtomSQL = `
UPDATE knowledge_atoms SET
    title            = COALESCE($3, title),
    content_markdown = COALESCE($4, content_markdown),
    content_plaintext = COALESCE($5, content_plaintext),
    language_code    = COALESCE($6, language_code),
    state            = COALESCE($7, state),
    custom_attrs     = $8,
    updated_at       = now(),
    version          = version + 1
WHERE atom_id = $1 AND tenant_id = $2 AND version = $9 AND state != 'deleted'
RETURNING version, state, updated_at`

func (r *PostgresAtomRepository) Update(ctx context.Context, atom *domain.KnowledgeAtom) (*domain.KnowledgeAtom, error) {
	customAttrs := atom.CustomAttrs
	if customAttrs == nil {
		customAttrs = map[string]string{}
	}

	row := r.pool.QueryRow(ctx, updateAtomSQL,
		atom.ID, atom.TenantID,
		strPtr(atom.Title),
		strPtr(atom.ContentMarkdown),
		strPtr(atom.ContentPlaintext),
		strPtr(atom.LanguageCode),
		strPtr(string(atom.State)),
		customAttrs,
		atom.Version,
	)

	if err := row.Scan(&atom.Version, &atom.State, &atom.UpdatedAt); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrConflict
		}
		return nil, err
	}

	return atom, nil
}

const deleteAtomSQL = `UPDATE knowledge_atoms SET state = 'deleted', updated_at = now() WHERE atom_id = $1 AND tenant_id = $2`
const hardDeleteAtomSQL = `DELETE FROM knowledge_atoms WHERE atom_id = $1 AND tenant_id = $2`

func (r *PostgresAtomRepository) Delete(ctx context.Context, tenantID, atomID uuid.UUID, hardDelete bool) error {
	if hardDelete {
		_, err := r.pool.Exec(ctx, hardDeleteAtomSQL, atomID, tenantID)
		return err
	}
	_, err := r.pool.Exec(ctx, deleteAtomSQL, atomID, tenantID)
	return err
}

func (r *PostgresAtomRepository) BatchCreate(ctx context.Context, inputs []*domain.CreateAtomInput) ([]*domain.KnowledgeAtom, []int, error) {
	atoms := make([]*domain.KnowledgeAtom, 0, len(inputs))
	var failed []int

	for i, input := range inputs {
		atom, err := r.Create(ctx, input)
		if err != nil {
			failed = append(failed, i)
			continue
		}
		atoms = append(atoms, atom)
	}

	return atoms, failed, nil
}

// --- Helpers ---

func nullUUID(id *uuid.UUID) *uuid.UUID {
	if id == nil {
		return nil
	}
	return id
}

func nullAtomType(t *domain.AtomType) *string {
	if t == nil {
		return nil
	}
	s := string(*t)
	return &s
}

func nullAtomState(s *domain.AtomState) *string {
	if s == nil {
		return nil
	}
	ss := string(*s)
	return &ss
}

func nullTime(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	return t
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}