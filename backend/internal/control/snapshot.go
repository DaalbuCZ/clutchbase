package control

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type querier interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
	QueryRow(context.Context, string, ...any) pgx.Row
	Exec(context.Context, string, ...any) (pgconn.CommandTag, error)
}

type snapshotKey struct{}

type snapshotTx struct {
	tx      pgx.Tx
	version string
}

// q returns the open read snapshot for ctx, so every query in one published
// state observes the same committed database state.
func (a *API) q(ctx context.Context) querier {
	if s, ok := ctx.Value(snapshotKey{}).(*snapshotTx); ok {
		return s.tx
	}
	return a.DB
}

func snapshotVersion(ctx context.Context) string {
	if s, ok := ctx.Value(snapshotKey{}).(*snapshotTx); ok {
		return s.version
	}
	return ""
}

// withSnapshot runs read in one REPEATABLE READ READ ONLY transaction. The
// version is the snapshot's xmax: a later snapshot never has a smaller one, so
// clients can discard older states that arrive after newer ones.
func (a *API) withSnapshot(ctx context.Context, read func(context.Context) error) error {
	if _, ok := ctx.Value(snapshotKey{}).(*snapshotTx); ok {
		return read(ctx)
	}
	tx, err := a.DB.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	s := &snapshotTx{tx: tx}
	if err := tx.QueryRow(ctx, "SELECT pg_snapshot_xmax(pg_current_snapshot())::text").Scan(&s.version); err != nil {
		return err
	}
	if err := read(context.WithValue(ctx, snapshotKey{}, s)); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
