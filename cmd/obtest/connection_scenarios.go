package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/cocosip/go-oceanbase"
)

const (
	collationCharset    = "utf8mb4"
	collationBin        = "utf8mb4_bin"
	collationGeneralCI  = "utf8mb4_general_ci"
	createDatabaseTable = "PROBE"
	readTimeoutBudget   = time.Second
)

var collationFixtures = []string{collationBin, collationGeneralCI}

// runCollation verifies that an explicit MySQL connection collation is
// restored by initialization after an overriding InitSQL and after ChangeUser,
// governs literal comparison, and preserves Unicode parameters.
func runCollation(ctx context.Context, s *scenario) error {
	for _, collation := range collationFixtures {
		if err := checkCollationSession(ctx, s, collation); err != nil {
			return err
		}
	}
	s.observe("collations", strings.Join(collationFixtures, ","))
	return nil
}

func checkCollationSession(ctx context.Context, s *scenario, collation string) (err error) {
	wantEqual, err := collationEquality(collation)
	if err != nil {
		return err
	}
	cfg := s.cfg
	cfg.Session.Charset = collationCharset
	cfg.Session.Collation = collation
	cfg.Session.InitSQL = append(append([]string(nil), cfg.Session.InitSQL...), "SET NAMES latin1")
	db, err := openDatabase(cfg)
	if err != nil {
		return err
	}
	defer closeInto(db, &err)
	return withSession(ctx, db, func(c *sql.Conn) error {
		for round := range 2 {
			if round == 1 {
				if err := oceanbase.ChangeUser(ctx, c, oceanbase.Credentials{User: cfg.User, Password: cfg.Password}, cfg.Database); err != nil {
					return err
				}
			}
			var client, connection, result, actual string
			if err := c.QueryRowContext(ctx, "SELECT @@character_set_client,@@character_set_connection,@@character_set_results,@@collation_connection").Scan(&client, &connection, &result, &actual); err != nil {
				return err
			}
			if err := expect(client == collationCharset && connection == client && result == client && actual == collation, "character sets or collation not restored after initialization"); err != nil {
				return err
			}
			var equal int
			if err := c.QueryRowContext(ctx, "SELECT 'a' = 'A'").Scan(&equal); err != nil {
				return err
			}
			if err := expect(equal == wantEqual, "connection collation did not control literal comparison"); err != nil {
				return err
			}
			var text string
			if err := c.QueryRowContext(ctx, "SELECT ?", collationParameterValue).Scan(&text); err != nil {
				return err
			}
			if err := expect(text == collationParameterValue, "collation parameter round trip changed value"); err != nil {
				return err
			}
		}
		return nil
	})
}

const collationParameterValue = "中文😀"

func collationEquality(collation string) (int, error) {
	switch collation {
	case collationBin:
		return 0, nil
	case collationGeneralCI:
		return 1, nil
	default:
		return 0, checkFailure("unsupported collation fixture")
	}
}

// runCreateDatabase verifies the MySQL-only CreateDatabaseIfMissing lifecycle:
// a uniquely named database is created and selected, InitSQL runs after the new
// database is selected, a replacement physical connection reuses it and keeps
// its data, and the scenario-owned database is dropped in cleanup.
func runCreateDatabase(ctx context.Context, s *scenario) (err error) {
	name := databaseFixtureName(s.prefix)
	var exists int
	if err = s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM information_schema.SCHEMATA WHERE SCHEMA_NAME=?", name).Scan(&exists); err != nil {
		return err
	}
	if err = expect(exists == 0, "generated database fixture already exists"); err != nil {
		return err
	}
	record := &objectRecord{Kind: "DATABASE", Name: name, State: "create_unconfirmed"}
	s.objects = append(s.objects, record)
	s.cleanups = append(s.cleanups, cleanupAction{"drop database " + name, func(ctx context.Context) error {
		_, err := s.db.ExecContext(ctx, "DROP DATABASE IF EXISTS `"+name+"`")
		if err != nil {
			record.State = cleanupFailed
		} else {
			record.State = "dropped"
		}
		return err
	}})
	cfg := s.cfg
	cfg.Database = name
	cfg.CreateDatabaseIfMissing = true
	// This probe must run only after the created database has been selected.
	cfg.Session.InitSQL = []string{"CREATE TABLE IF NOT EXISTS " + createDatabaseTable + " (ID INTEGER PRIMARY KEY)"}
	created, err := openDatabase(cfg)
	if err != nil {
		return err
	}
	defer closeInto(created, &err)
	created.SetMaxIdleConns(0)
	for round := range 2 {
		if err = withSession(ctx, created, func(c *sql.Conn) error {
			actual, err := oceanbase.CurrentCatalog(ctx, c)
			if err != nil {
				return err
			}
			if err = expect(actual == name, "created database was not selected"); err != nil {
				return err
			}
			if round == 0 {
				record.State = objectStateCreated
				if _, err = c.ExecContext(ctx, "INSERT INTO "+createDatabaseTable+" VALUES(42)"); err != nil {
					return err
				}
			}
			var value int
			if err = c.QueryRowContext(ctx, "SELECT ID FROM "+createDatabaseTable).Scan(&value); err != nil {
				return err
			}
			return expect(value == 42, "created database data changed across connection replacement")
		}); err != nil {
			return err
		}
	}
	s.observe("database_state", "created and selected on replacement physical connections")
	return nil
}

func databaseFixtureName(prefix string) string {
	return "obgdb_" + strings.ToLower(prefix)
}

// runReadTimeout verifies ReadTimeout independently of the caller's context:
// a blocked lock wait returns a network timeout, the session is evicted, the
// pool replaces it, and the waiting statement leaves no persisted change.
func runReadTimeout(ctx context.Context, s *scenario) (err error) {
	table, holder, err := lockedRow(ctx, s)
	if holder != nil {
		defer rollbackInto(holder, &err)
	}
	if err != nil {
		return err
	}
	cfg := s.cfg
	cfg.ReadTimeout = readTimeoutBudget
	waiterDB, err := openDatabase(cfg)
	if err != nil {
		return err
	}
	defer closeInto(waiterDB, &err)
	waiterDB.SetMaxOpenConns(1)
	if err = readTimeoutWaiter(ctx, waiterDB, table); err != nil {
		return err
	}
	if err = expect(waiterDB.Stats().Idle == 0, "read-timeout session returned to the pool"); err != nil {
		return err
	}
	if err = waiterDB.PingContext(ctx); err != nil {
		return err
	}
	if err = holder.Rollback(); err != nil {
		return err
	}
	var value int
	if err = s.db.QueryRowContext(ctx, "SELECT V FROM "+table+" WHERE ID=1").Scan(&value); err != nil {
		return err
	}
	if err = expect(value == 0, "read-timeout waiter changed persisted data"); err != nil {
		return err
	}
	s.observe("read_timeout", "blocked read timed out, session evicted and replacement initialized")
	return nil
}

func readTimeoutWaiter(ctx context.Context, db *sql.DB, table string) (err error) {
	c, err := db.Conn(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := c.Close(); closeErr != nil && !errors.Is(closeErr, sql.ErrConnDone) {
			err = errors.Join(err, closeErr)
		}
	}()
	_, outcome := c.ExecContext(ctx, "SELECT ID FROM "+table+" WHERE ID=1 FOR UPDATE")
	if err = validateReadTimeout(ctx, outcome); err != nil {
		return err
	}
	pingErr := c.PingContext(ctx)
	if !errors.Is(pingErr, driver.ErrBadConn) && !errors.Is(pingErr, sql.ErrConnDone) {
		return checkFailure("read-timeout session remained usable")
	}
	return nil
}

func validateReadTimeout(ctx context.Context, outcome error) error {
	var timeout net.Error
	if !errors.As(outcome, &timeout) || !timeout.Timeout() || errors.Is(outcome, driver.ErrBadConn) ||
		errors.Is(outcome, context.DeadlineExceeded) || ctx.Err() != nil {
		return checkFailure("read timeout did not produce an independent network timeout")
	}
	return nil
}

// runSkipVersionProbe verifies that SkipVersionProbe keeps ordinary read-only
// transactions usable while version-gated features stay disabled; Oracle-mode
// sensitive cursors must reject without a server version.
func runSkipVersionProbe(ctx context.Context, s *scenario) (err error) {
	if !s.cfg.Session.SkipVersionProbe {
		return checkFailure("version probe was not disabled by scenario configuration")
	}
	return withSession(ctx, s.db, func(c *sql.Conn) (err error) {
		tx, err := c.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
		if err != nil {
			return err
		}
		defer rollbackInto(tx, &err)
		var value int
		if err = tx.QueryRowContext(ctx, s.scalar("SELECT ?"), 42).Scan(&value); err != nil {
			return err
		}
		if err = expect(value == 42, "transaction query failed without version probe"); err != nil {
			return err
		}
		if err = tx.Rollback(); err != nil {
			return err
		}
		if s.mode == oceanbase.CompatibilityModeOracle {
			_, err = oceanbase.OpenCursor(ctx, c, "SELECT ID FROM "+s.prefix+"_T", oceanbase.CursorOptions{Mode: oceanbase.CursorSensitive})
			if !errors.Is(err, oceanbase.ErrUnsupported) {
				return checkFailure("unknown version enabled sensitive cursor")
			}
			err = nil
		}
		return c.PingContext(ctx)
	})
}
