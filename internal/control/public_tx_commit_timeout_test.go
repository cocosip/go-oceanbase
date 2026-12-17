package control_test

import (
	context "context"
	sql "database/sql"
	errors "errors"
	testing "testing"
	time "time"
	_ "time/tzdata"

	oceanbase "github.com/cocosip/go-oceanbase"
	config "github.com/cocosip/go-oceanbase/config"
	testpeer "github.com/cocosip/go-oceanbase/internal/testpeer"
	wire "github.com/cocosip/go-oceanbase/internal/wire"
)

// TestCommitTimeoutWhenTransactionContextDetached covers callers that detach
// the transaction from their operation deadline: COMMIT must still be bounded
// by CommitTimeout and the session must be discarded.
func TestCommitTimeoutWhenTransactionContextDetached(t *testing.T) {
	for _, mode := range []config.CompatibilityMode{config.CompatibilityModeMySQL, config.CompatibilityModeOracle} {
		t.Run(map[config.CompatibilityMode]string{config.CompatibilityModeMySQL: transactionMySQLLabel, config.CompatibilityModeOracle: transactionOracleLabel}[mode], func(t *testing.T) {
			status := byte(2)
			start := []txStep{{testMySQLReadWrite, 3}}
			if mode == config.CompatibilityModeOracle {
				status = 6
				start = []txStep{{testAutocommitOff, 4}, {testOracleReadWrite, 5}}
			}
			closed := make(chan struct{})
			connector, err := oceanbase.NewConnector(config.Config{
				User:              testUser,
				CompatibilityMode: mode,
				Limits:            config.Limits{CommitTimeout: 100 * time.Millisecond},
				DialContext: testpeer.PeerDial(t, func(peerctx context.Context, p *wire.PacketIO) {
					defer close(closed)
					if !testpeer.ServeConnect(peerctx, t, p, status) || !testpeer.ServeBaseline(peerctx, t, p, status) {
						return
					}
					peerctx = context.Background()
					if !serveTxSteps(peerctx, t, p, start) || !testpeer.ReadQuery(peerctx, t, p, testCommitSQL) {
						return
					}
					p.ResetSequence()
					if _, err := p.ReadMessage(peerctx); err == nil {
						t.Error("timed-out COMMIT retained its connection or sent another command")
					}
				}),
			})
			if err != nil {
				t.Fatal(err)
			}
			db := sql.OpenDB(connector)
			defer func() { _ = db.Close() }()

			opCtx, cancelOp := context.WithTimeout(context.Background(), 20*time.Millisecond)
			defer cancelOp()
			txCtx, cancelTx := context.WithCancel(context.WithoutCancel(opCtx))
			defer cancelTx()
			tx, err := db.BeginTx(txCtx, nil)
			if err != nil {
				t.Fatal(err)
			}
			<-opCtx.Done()
			started := time.Now()
			err = tx.Commit()
			elapsed := time.Since(started)
			select {
			case <-closed:
			case <-time.After(2 * time.Second):
				t.Fatal("timed-out COMMIT did not close its physical connection")
			}
			if !errors.Is(err, oceanbase.ErrCommitUnknown) || !errors.Is(err, context.DeadlineExceeded) {
				t.Fatalf("COMMIT timeout error = %v, want ErrCommitUnknown joined with deadline exceeded", err)
			}
			if elapsed > time.Second {
				t.Fatalf("COMMIT ignored CommitTimeout: returned after %v", elapsed)
			}
			if db.Stats().OpenConnections != 0 || db.Stats().Idle != 0 {
				t.Fatalf("timed-out COMMIT connection was reused: %+v", db.Stats())
			}
			if err = tx.Rollback(); !errors.Is(err, sql.ErrTxDone) {
				t.Fatalf("timed-out COMMIT allowed rollback: %v", err)
			}
		})
	}
}
