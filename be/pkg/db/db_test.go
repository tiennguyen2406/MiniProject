package db_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/tiennguyen2406/MiniProject/pkg/db"
	"github.com/tiennguyen2406/MiniProject/pkg/tenant"
)

func TestInTxRequiresTenant(t *testing.T) {
	// Passing a dummy non-nil pointer ensures we fail on missing tenant before touching the pool.
	err := db.InTx(context.Background(), &pgxpool.Pool{}, func(tx pgx.Tx) error {
		return nil
	})
	if !errors.Is(err, tenant.ErrMissingTenant) {
		t.Fatalf("got %v, want ErrMissingTenant", err)
	}
}
