package repository_test

import (
	"context"
	"testing"
	"time"

	"golang-sqlx/repository"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/jmoiron/sqlx"
)

const testPostgresDSN = "postgres://postgres:postgres@localhost:5432/golang_sqlx?sslmode=disable"

const repoTestActorID = 9001

func connectTestSqlxDB(t *testing.T) *sqlx.DB {
	t.Helper()

	db, err := sqlx.Connect("pgx", testPostgresDSN)
	if err != nil {
		t.Skipf("skipping repository test: postgres not reachable: %v", err)
	}

	return db
}

func resetFixtureRows(t *testing.T, db *sqlx.DB, actorID int64) {
	t.Helper()

	if _, err := db.Exec("DELETE FROM audit_log WHERE actor_id = $1", actorID); err != nil {
		t.Fatalf("reset fixture rows: %v", err)
	}
}

func TestAuditLogRepositoryDB_Create(t *testing.T) {
	db := connectTestSqlxDB(t)
	resetFixtureRows(t, db, repoTestActorID)

	repo := repository.NewAuditLogRepositoryDB(db)

	entityID := int64(555)
	metadata := map[string]any{"ip": "10.0.0.1", "attempt": float64(3)}

	created, err := repo.Create(context.Background(), repository.AuditLog{
		ActorID:    repoTestActorID,
		Action:     "login",
		EntityType: "session",
		EntityID:   &entityID,
		Metadata:   metadata,
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if created.ID <= 0 {
		t.Errorf("ID = %d, want > 0", created.ID)
	}
	if created.CreatedAt.IsZero() {
		t.Error("CreatedAt is zero, want the database-assigned timestamp")
	}
	if created.EntityID == nil || *created.EntityID != entityID {
		t.Errorf("EntityID = %v, want %d", created.EntityID, entityID)
	}
	if created.Metadata["ip"] != "10.0.0.1" || created.Metadata["attempt"] != float64(3) {
		t.Errorf("Metadata = %v, want the seeded map to round trip", created.Metadata)
	}
}

func TestAuditLogRepositoryDB_Create_NilMetadataAndEntityID(t *testing.T) {
	db := connectTestSqlxDB(t)
	resetFixtureRows(t, db, repoTestActorID)

	repo := repository.NewAuditLogRepositoryDB(db)

	created, err := repo.Create(context.Background(), repository.AuditLog{
		ActorID:    repoTestActorID,
		Action:     "logout",
		EntityType: "session",
	})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}

	if created.EntityID != nil {
		t.Errorf("EntityID = %v, want nil", created.EntityID)
	}
	if len(created.Metadata) != 0 {
		t.Errorf("Metadata = %v, want empty map", created.Metadata)
	}
}

func TestAuditLogRepositoryDB_ListByActor(t *testing.T) {
	db := connectTestSqlxDB(t)
	resetFixtureRows(t, db, repoTestActorID)

	repo := repository.NewAuditLogRepositoryDB(db)
	ctx := context.Background()

	base := time.Date(2026, time.August, 1, 0, 0, 0, 0, time.UTC)
	seeded := []struct {
		action    string
		createdAt time.Time
	}{
		{"a", base},
		{"b", base},
		{"c", base.Add(time.Second)},
		{"d", base.Add(2 * time.Second)},
	}

	for _, s := range seeded {
		if _, err := db.Exec(
			`INSERT INTO audit_log (actor_id, action, entity_type, metadata, created_at)
			 VALUES ($1, $2, $3, $4, $5)`,
			repoTestActorID, s.action, "session", []byte("{}"), s.createdAt,
		); err != nil {
			t.Fatalf("seed fixture row %q: %v", s.action, err)
		}
	}

	result, err := repo.ListByActor(ctx, repository.ListByActorParams{
		ActorID: repoTestActorID,
		Page:    1,
		Limit:   2,
	})
	if err != nil {
		t.Fatalf("ListByActor() error = %v", err)
	}

	if result.TotalItems != int64(len(seeded)) {
		t.Fatalf("TotalItems = %d, want %d", result.TotalItems, len(seeded))
	}
	if len(result.Items) != 2 {
		t.Fatalf("len(Items) = %d, want 2", len(result.Items))
	}
	if result.Items[0].Action != "d" || result.Items[1].Action != "c" {
		t.Fatalf("page 1 order = [%s, %s], want [d, c]", result.Items[0].Action, result.Items[1].Action)
	}

	page2, err := repo.ListByActor(ctx, repository.ListByActorParams{
		ActorID: repoTestActorID,
		Page:    2,
		Limit:   2,
	})
	if err != nil {
		t.Fatalf("ListByActor() page 2 error = %v", err)
	}
	if len(page2.Items) != 2 {
		t.Fatalf("len(page2.Items) = %d, want 2", len(page2.Items))
	}
	if page2.Items[0].ID <= page2.Items[1].ID {
		t.Fatalf("tied created_at rows not in strict id DESC order: id[0]=%d, id[1]=%d",
			page2.Items[0].ID, page2.Items[1].ID)
	}
}
