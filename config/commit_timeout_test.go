package config

import (
	"testing"
	"time"
)

func TestDSNCommitTimeout(t *testing.T) {
	cfg, err := ParseDSN("oceanbase://app@localhost/example?commitTimeout=250ms")
	if err != nil || cfg.Limits.CommitTimeout != 250*time.Millisecond {
		t.Fatalf("commitTimeout=%v err=%v", cfg.Limits.CommitTimeout, err)
	}
	cfg, err = ParseDSN("oceanbase://app@localhost/example?commitTimeout=0s")
	if err != nil || cfg.Limits.CommitTimeout != 10*time.Second {
		t.Fatalf("zero commitTimeout did not use the default: %v err=%v", cfg.Limits.CommitTimeout, err)
	}
	for _, value := range []string{"", "-1ns", "1", "never", "0s&commitTimeout=1s"} {
		if _, err := ParseDSN("oceanbase://app@localhost/example?commitTimeout=" + value); err == nil {
			t.Fatalf("accepted commitTimeout=%q", value)
		}
	}
}
