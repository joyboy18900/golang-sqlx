package repository

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jmoiron/sqlx"
)

const (
	insertAuditLogSQL = `
		INSERT INTO audit_log (actor_id, action, entity_type, entity_id, metadata)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id, actor_id, action, entity_type, entity_id, metadata, created_at
	`

	countAuditLogByActorSQL = `SELECT COUNT(*) FROM audit_log WHERE actor_id = $1`

	listAuditLogByActorSQL = `
		SELECT id, actor_id, action, entity_type, entity_id, metadata, created_at
		FROM audit_log
		WHERE actor_id = $1
		ORDER BY created_at DESC, id DESC
		LIMIT $2 OFFSET $3
	`
)

type auditLogRow struct {
	ID         int64     `db:"id"`
	ActorID    int64     `db:"actor_id"`
	Action     string    `db:"action"`
	EntityType string    `db:"entity_type"`
	EntityID   *int64    `db:"entity_id"`
	Metadata   []byte    `db:"metadata"`
	CreatedAt  time.Time `db:"created_at"`
}

type auditLogRepositoryDB struct {
	db *sqlx.DB
}

func NewAuditLogRepositoryDB(db *sqlx.DB) AuditLogRepository {
	return auditLogRepositoryDB{db: db}
}

func (r auditLogRepositoryDB) Create(ctx context.Context, entry AuditLog) (*AuditLog, error) {
	row, err := toRow(entry)
	if err != nil {
		return nil, fmt.Errorf("create audit log: %w", err)
	}

	var created auditLogRow
	err = r.db.QueryRowxContext(ctx, insertAuditLogSQL,
		row.ActorID, row.Action, row.EntityType, row.EntityID, row.Metadata,
	).StructScan(&created)
	if err != nil {
		return nil, fmt.Errorf("create audit log: %w", err)
	}

	entry, err = toDomain(created)
	if err != nil {
		return nil, fmt.Errorf("create audit log: %w", err)
	}

	return &entry, nil
}

func (r auditLogRepositoryDB) ListByActor(ctx context.Context, params ListByActorParams) (ListByActorResult, error) {
	var total int64
	if err := r.db.GetContext(ctx, &total, countAuditLogByActorSQL, params.ActorID); err != nil {
		return ListByActorResult{}, fmt.Errorf("count audit log by actor: %w", err)
	}

	offset := (params.Page - 1) * params.Limit
	var rows []auditLogRow
	if err := r.db.SelectContext(ctx, &rows, listAuditLogByActorSQL, params.ActorID, params.Limit, offset); err != nil {
		return ListByActorResult{}, fmt.Errorf("list audit log by actor: %w", err)
	}

	entries := make([]AuditLog, len(rows))
	for i, row := range rows {
		entry, err := toDomain(row)
		if err != nil {
			return ListByActorResult{}, fmt.Errorf("list audit log by actor: %w", err)
		}
		entries[i] = entry
	}

	return ListByActorResult{Items: entries, TotalItems: total}, nil
}

func toRow(entry AuditLog) (auditLogRow, error) {
	metadata := entry.Metadata
	if metadata == nil {
		metadata = map[string]any{}
	}

	raw, err := json.Marshal(metadata)
	if err != nil {
		return auditLogRow{}, fmt.Errorf("marshal metadata: %w", err)
	}

	return auditLogRow{
		ID:         entry.ID,
		ActorID:    entry.ActorID,
		Action:     entry.Action,
		EntityType: entry.EntityType,
		EntityID:   entry.EntityID,
		Metadata:   raw,
		CreatedAt:  entry.CreatedAt,
	}, nil
}

func toDomain(row auditLogRow) (AuditLog, error) {
	metadata := map[string]any{}
	if len(row.Metadata) > 0 {
		if err := json.Unmarshal(row.Metadata, &metadata); err != nil {
			return AuditLog{}, fmt.Errorf("unmarshal metadata: %w", err)
		}
	}

	return AuditLog{
		ID:         row.ID,
		ActorID:    row.ActorID,
		Action:     row.Action,
		EntityType: row.EntityType,
		EntityID:   row.EntityID,
		Metadata:   metadata,
		CreatedAt:  row.CreatedAt,
	}, nil
}
