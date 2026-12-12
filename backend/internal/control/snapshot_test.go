package control

import (
	"context"
	"strconv"
	"testing"
)

func TestWorkspaceSnapshotVersionIncreasesAndReadsOneState(t *testing.T) {
	a := integrationAPI(t)
	ctx := context.Background()
	first, err := a.workspace(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.DB.Exec(ctx, `INSERT INTO players(steam_id) VALUES('76561198000000001')`); err != nil {
		t.Fatal(err)
	}
	second, err := a.workspace(ctx)
	if err != nil {
		t.Fatal(err)
	}
	v1, err1 := strconv.ParseUint(first.Version, 10, 64)
	v2, err2 := strconv.ParseUint(second.Version, 10, 64)
	if err1 != nil || err2 != nil || v2 <= v1 {
		t.Fatalf("versions %q then %q must increase after a commit", first.Version, second.Version)
	}
	// A commit made during a snapshot read is not visible to that read.
	err = a.withSnapshot(ctx, func(ctx context.Context) error {
		before, err := a.workspace(ctx)
		if err != nil {
			return err
		}
		if _, err := a.DB.Exec(context.Background(), `INSERT INTO players(steam_id) VALUES('76561198000000002')`); err != nil {
			return err
		}
		after, err := a.workspace(ctx)
		if err != nil {
			return err
		}
		if len(after.Players) != len(before.Players) || after.Version != before.Version {
			t.Fatalf("snapshot changed mid-read: %d/%s then %d/%s", len(before.Players), before.Version, len(after.Players), after.Version)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
