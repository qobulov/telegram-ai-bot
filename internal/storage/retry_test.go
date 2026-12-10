package storage

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// A transaction ended by a deadlock runs again; any other error, or a
// deadlock every time, is returned.
func TestInTxRunsAgainAfterADeadlock(t *testing.T) {
	store := newTestStore(t)
	deadlock := fmt.Errorf("bump: %w", &pgconn.PgError{Code: "40P01"})
	other := errors.New("not enough tokens")
	cases := map[string]struct {
		errs     []error
		wantRuns int
		want     error
	}{
		"a deadlock, then done": {[]error{deadlock, nil}, 2, nil},
		"another error":         {[]error{other}, 1, other},
		"a deadlock every time": {[]error{deadlock, deadlock, deadlock, nil}, deadlockTries, deadlock},
		"done the first time":   {[]error{nil}, 1, nil},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			runs := 0
			err := store.inTx(context.Background(), func(tx pgx.Tx) error {
				runs++
				return c.errs[runs-1]
			})
			if runs != c.wantRuns || !errors.Is(err, c.want) {
				t.Errorf("runs = %d, err = %v; want %d, %v", runs, err, c.wantRuns, c.want)
			}
		})
	}
}
