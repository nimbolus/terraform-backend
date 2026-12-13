package redis

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	redigo "github.com/gomodule/redigo/redis"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nimbolus/terraform-backend/pkg/client/redis/redistest"
	"github.com/nimbolus/terraform-backend/pkg/lock/util"
	"github.com/nimbolus/terraform-backend/pkg/terraform"
)

func TestLock(t *testing.T) {
	l := NewLock(redistest.NewPoolIfIntegrationTest(t), 0)

	util.LockTest(t, l)
}

func TestGetLock(t *testing.T) {
	l := NewLock(redistest.NewPoolIfIntegrationTest(t), 0)

	expectedLock := uuid.New().String()

	s := &terraform.State{
		ID:      terraform.GetStateID("test", "test"),
		Project: "test",
		Name:    "test",
		Lock:    terraform.LockInfo{ID: expectedLock},
	}

	{
		err := l.setLock(s)
		if err != nil {
			t.Error(err)
		}
	}

	// retrieve it again
	{
		lock, err := l.getLock(s)
		if err != nil {
			t.Error(err)
		}

		if lock.ID != expectedLock {
			t.Errorf("lock mismatch: %s != %s", lock.ID, expectedLock)
		}
	}

	// delete lock
	{
		err := l.deleteLock(s)
		if err != nil {
			t.Error(err)
		}
	}
}

// TestLockDifferentStatesInParallel checks that runs on different states don't block each other.
func TestLockDifferentStatesInParallel(t *testing.T) {
	l := NewLock(redistest.NewPoolIfIntegrationTest(t), 0)

	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			s := &terraform.State{ID: uuid.New().String(), Lock: terraform.LockInfo{ID: uuid.New().String()}}

			locked, err := l.Lock(s)
			assert.NoError(t, err)
			assert.True(t, locked)

			lock, err := l.GetLock(s)
			assert.NoError(t, err)
			assert.Equal(t, s.Lock.ID, lock.ID)

			unlocked, err := l.Unlock(s)
			assert.NoError(t, err)
			assert.True(t, unlocked)
		})
	}
	wg.Wait()
}

// TestLockSameStateInParallel checks that only one of several runs gets the lock of a state.
func TestLockSameStateInParallel(t *testing.T) {
	l := NewLock(redistest.NewPoolIfIntegrationTest(t), time.Minute)
	id := uuid.New().String()

	var (
		wg      sync.WaitGroup
		winners atomic.Int32
	)
	for range 10 {
		wg.Go(func() {
			locked, err := l.Lock(&terraform.State{ID: id, Lock: terraform.LockInfo{ID: uuid.New().String()}})
			assert.NoError(t, err)
			if locked {
				winners.Add(1)
			}
		})
	}
	wg.Wait()

	require.EqualValues(t, 1, winners.Load())
}

func TestExpiry(t *testing.T) {
	pool := redistest.NewPoolIfIntegrationTest(t)

	conn := pool.Get()
	defer func() { _ = conn.Close() }()

	for _, expiry := range []time.Duration{0, time.Hour} {
		l := NewLock(pool, expiry)
		s := &terraform.State{ID: uuid.New().String(), Lock: terraform.LockInfo{ID: uuid.New().String()}}

		locked, err := l.Lock(s)
		require.NoError(t, err)
		require.True(t, locked)

		ttl, err := redigo.Int(conn.Do("TTL", s.ID))
		require.NoError(t, err)

		if expiry == 0 {
			require.Equal(t, -1, ttl, "the lock must not expire")
		} else {
			require.InDelta(t, expiry.Seconds(), ttl, 10)
		}

		unlocked, err := l.Unlock(s)
		require.NoError(t, err)
		require.True(t, unlocked)
	}
}
