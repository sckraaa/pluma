//go:build integration

package listening

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/teamgram/teamgram-server/pkg/testinfra"
)

// The scripts run on the production Redis here; the unit tests run them on
// miniredis, whose Lua is an imitation.

var itRedis *testinfra.Redis

func TestMain(m *testing.M) {
	ctx := context.Background()
	var err error
	if itRedis, err = testinfra.StartRedis(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := m.Run()
	_ = itRedis.Terminate(ctx)
	os.Exit(code)
}

// itUsers returns the first of a thousand users of a test's own.
var itUserSeq = int64(os.Getpid()) << 20

func itUsers() int64 {
	itUserSeq += 1000
	return itUserSeq
}

func itStore(t *testing.T) *Store {
	t.Helper()
	s, err := NewStore(itRedis.KvConf())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRedisScenarios(t *testing.T) { runScenarios(t, itStore(t), itUsers()) }

func TestRedisRuleDuringPush(t *testing.T) { ruleDuringPush(t, itStore(t), itUsers()) }

func TestRedisWorkersAtOnce(t *testing.T) {
	if n := oncePerPush(t, itStore(t), itUsers(), 16); n != 1 {
		t.Errorf("%d workers got the push, want 1", n)
	}
}

func TestRedisViewers(t *testing.T) { viewers(t, itStore(t), itUsers()) }

func TestRedisReads(t *testing.T) { reads(t, itStore(t), itUsers()) }
