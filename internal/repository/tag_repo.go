package repository

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/google/uuid"

	"github.com/cv70/knowkeep/internal/domain"
)

// PostgresTagRepository implements domain.TagRepository.
type PostgresTagRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresTagRepository(pool *pgxpool.Pool) *PostgresTagRepository {
	return &PostgresTagRepository{pool: pool}
}

func (r *PostgresTagRepository) Create(ctx context.Context, tag *domain.Tag) (*domain.Tag, error) {
	tag.ID = uuid.Must(uuid.NewV7())
	_, err := r.pool.Exec(ctx,
		`INSERT INTO tags (tag_id, tenant_id, name, color) VALUES ($1, $2, $3, $4)`,
		tag.ID, tag.TenantID, tag.Name, tag.Color,
	)
	return tag, err
}

func (r *PostgresTagRepository) List(ctx context.Context, tenantID uuid.UUID) ([]*domain.Tag, error) {
	rows, err := r.pool.Query(ctx,
		`SELECT tag_id, tenant_id, name, color, created_at FROM tags WHERE tenant_id = $1 ORDER BY name`,
		tenantID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var tags []*domain.Tag
	for rows.Next() {
		tag := &domain.Tag{}
		if err := rows.Scan(&tag.ID, &tag.TenantID, &tag.Name, &tag.Color, &tag.CreatedAt); err != nil {
			return nil, err
		}
		tags = append(tags, tag)
	}
	return tags, rows.Err()
}

func (r *PostgresTagRepository) Delete(ctx context.Context, tenantID, tagID uuid.UUID) error {
	res, err := r.pool.Exec(ctx, `DELETE FROM tags WHERE tag_id = $1 AND tenant_id = $2`, tagID, tenantID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// PostgresUnitOfWork implements domain.UnitOfWork using pgx transactions.
type PostgresUnitOfWork struct {
	tx          pgx.Tx
	atomRepo    domain.AtomRepository
	tagRepo     domain.TagRepository
}

func NewPostgresUnitOfWork(tx pgx.Tx) *PostgresUnitOfWork {
	return &PostgresUnitOfWork{
		tx:       tx,
		atomRepo: nil, // injected by factory
		tagRepo:  nil,
	}
}

func (u *PostgresUnitOfWork) Atoms() domain.AtomRepository     { return u.atomRepo }
func (u *PostgresUnitOfWork) Tags() domain.TagRepository       { return u.tagRepo }
func (u *PostgresUnitOfWork) Collections() domain.CollectionRepository { return nil }

func (u *PostgresUnitOfWork) Commit(ctx context.Context) error {
	return u.tx.Commit(ctx)
}

func (u *PostgresUnitOfWork) Rollback(ctx context.Context) error {
	return u.tx.Rollback(ctx)
}

// PostgresUnitOfWorkFactory creates PostgresUnitOfWork instances.
type PostgresUnitOfWorkFactory struct {
	pool *pgxpool.Pool
}

func NewPostgresUnitOfWorkFactory(pool *pgxpool.Pool) *PostgresUnitOfWorkFactory {
	return &PostgresUnitOfWorkFactory{pool: pool}
}

func (f *PostgresUnitOfWorkFactory) Begin(ctx context.Context) (domain.UnitOfWork, error) {
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	// Set tenant context
	tx.Exec(ctx, `SELECT set_config('app.current_tenant', $1, true)`, "00000000-0000-0000-0000-000000000001")
	return &PostgresUnitOfWork{
		tx:       tx,
		atomRepo: nil, // TODO: inject tx-scoped repos here
		tagRepo:  nil,
	}, nil
}

