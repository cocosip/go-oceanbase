package main

import (
	"context"
	"database/sql/driver"
	"errors"
	"fmt"
	"net"
	"testing"

	"github.com/cocosip/go-oceanbase"
)

type fixtureReadTimeout struct{}

func (fixtureReadTimeout) Error() string   { return "fixture read timeout" }
func (fixtureReadTimeout) Timeout() bool   { return true }
func (fixtureReadTimeout) Temporary() bool { return true }

type fixtureReadFailure struct{}

func (fixtureReadFailure) Error() string   { return "fixture read failure" }
func (fixtureReadFailure) Timeout() bool   { return false }
func (fixtureReadFailure) Temporary() bool { return false }

func TestReadTimeoutOutcomeClassification(t *testing.T) {
	ctx := context.Background()
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := validateReadTimeout(ctx, fixtureReadTimeout{}); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		outcome error
		ctx     context.Context
	}{
		"nil":              {nil, ctx},
		"plain-error":      {errors.New("not a network timeout"), ctx},
		"non-timeout":      {fixtureReadFailure{}, ctx},
		"bad-connection":   {errors.Join(fixtureReadTimeout{}, driver.ErrBadConn), ctx},
		"context-deadline": {errors.Join(fixtureReadTimeout{}, context.DeadlineExceeded), ctx},
		"canceled-context": {fixtureReadTimeout{}, canceled},
	} {
		t.Run(name, func(t *testing.T) {
			if err := validateReadTimeout(tc.ctx, tc.outcome); err == nil {
				t.Fatal("unrelated failure accepted as an independent read timeout")
			}
		})
	}
}

func TestCollationEqualityAndFixtures(t *testing.T) {
	if got, err := collationEquality(collationBin); err != nil || got != 0 {
		t.Fatalf("bin equality=%d err=%v", got, err)
	}
	if got, err := collationEquality(collationGeneralCI); err != nil || got != 1 {
		t.Fatalf("general_ci equality=%d err=%v", got, err)
	}
	if _, err := collationEquality("utf8mb4_unknown"); err == nil {
		t.Fatal("unknown collation fixture accepted")
	}
}

func TestDatabaseFixtureName(t *testing.T) {
	prefix := "OBT_ABCDEF123456_99_99"
	name := databaseFixtureName(prefix)
	lower := "obgdb_obt_abcdef123456_99_99"
	if name != lower {
		t.Fatalf("fixture name=%q want %q", name, lower)
	}
	if len(name) > 64 || name == databaseFixtureName("OBT_OTHER") {
		t.Fatalf("fixture name invalid or not unique: %q", name)
	}
}

func TestSkipVersionProbeFixture(t *testing.T) {
	for _, mode := range []oceanbase.CompatibilityMode{oceanbase.CompatibilityModeMySQL, oceanbase.CompatibilityModeOracle} {
		t.Run(map[oceanbase.CompatibilityMode]string{oceanbase.CompatibilityModeMySQL: "mysql", oceanbase.CompatibilityModeOracle: "oracle"}[mode], func(t *testing.T) {
			query := "SELECT ?"
			if mode == oceanbase.CompatibilityModeOracle {
				query = "SELECT ? FROM dual"
			}
			steps := []fixtureStep{
				{query: "BEGIN"},
				{query: query, values: [][]driver.Value{{int64(42)}}, inspect: func(args []driver.NamedValue) {
					if len(args) != 1 || fmt.Sprint(args[0].Value) != "42" {
						t.Errorf("unexpected version-probe query argument: %#v", args)
					}
				}},
				{query: "ROLLBACK"},
			}
			if mode == oceanbase.CompatibilityModeOracle {
				steps = append(steps, fixtureStep{query: "", err: oceanbase.ErrUnsupported})
			}
			s := fixtureScenario(t, steps)
			s.mode = mode
			s.cfg.Session.SkipVersionProbe = true
			if err := runSkipVersionProbe(context.Background(), s); err != nil {
				t.Fatal(err)
			}
		})
	}
	s := fixtureScenario(t, nil)
	if err := runSkipVersionProbe(context.Background(), s); err == nil {
		t.Fatal("scenario ran without the skip-version configuration")
	}
}

var _ net.Error = fixtureReadTimeout{}
