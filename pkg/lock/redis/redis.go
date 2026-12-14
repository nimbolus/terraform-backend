package redis

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-redsync/redsync/v4"
	"github.com/go-redsync/redsync/v4/redis"
	rsredigo "github.com/go-redsync/redsync/v4/redis/redigo"
	redigo "github.com/gomodule/redigo/redis"
	log "github.com/sirupsen/logrus"

	"github.com/nimbolus/terraform-backend/pkg/terraform"
)

const (
	Name    = "redis"
	lockKey = "terraform-backend-state-lock"
)

type Lock struct {
	pool   *redigo.Pool
	rsPool redis.Pool
	client *redsync.Redsync
	expiry time.Duration
}

// NewLock creates a lock backend, whose state locks expire after the given time. With an expiry
// of zero, a state lock is only removed by an unlock.
func NewLock(pool *redigo.Pool, expiry time.Duration) *Lock {
	rsPool := rsredigo.NewPool(pool)

	return &Lock{
		pool:   pool,
		rsPool: rsPool,
		client: redsync.New(rsPool),
		expiry: expiry,
	}
}

func (r *Lock) GetName() string {
	return Name
}

func (r *Lock) Lock(s *terraform.State) (locked bool, err error) {
	// The mutex only protects the access to the state lock and is held for a few milliseconds, so
	// the default retries and expiry of redsync fit.
	mutex := r.client.NewMutex(lockKey + "-" + s.ID)

	if err := mutex.Lock(); err != nil {
		log.Errorf("failed to lock redsync mutex: %v", err)

		return false, err
	}

	defer func() {
		if _, mutErr := mutex.Unlock(); mutErr != nil {
			log.Errorf("failed to unlock redsync mutex: %v", mutErr)

			if err != nil {
				err = errors.Join(err, mutErr)
			}
		}
	}()

	// check if the state is already locked
	lock, err := r.getLock(s)
	if err != nil {
		if !errors.Is(err, redigo.ErrNil) {
			return false, err
		}

		// state is not locked
		// set the lock for the state
		if err := r.setLock(s); err != nil {
			return false, err
		}

		// you have the lock now
		return true, nil
	}

	// state is locked
	if lock.Equal(s.Lock) {
		return true, nil
	}

	s.Lock = lock

	return false, nil
}

func (r *Lock) Unlock(s *terraform.State) (unlocked bool, err error) {
	// The mutex only protects the access to the state lock and is held for a few milliseconds, so
	// the default retries and expiry of redsync fit.
	mutex := r.client.NewMutex(lockKey + "-" + s.ID)

	if err := mutex.Lock(); err != nil {
		log.Errorf("failed to lock redsync mutex: %v", err)

		return false, err
	}

	defer func() {
		if _, mutErr := mutex.Unlock(); mutErr != nil {
			log.Errorf("failed to unlock redsync mutex: %v", mutErr)

			if err != nil {
				err = errors.Join(err, mutErr)
			}
		}
	}()

	lock, err := r.getLock(s)
	if errors.Is(err, redigo.ErrNil) {
		return false, nil
	} else if err != nil {
		return false, err
	}

	if !lock.Equal(s.Lock) {
		return false, nil
	}

	if err := r.deleteLock(s); err != nil {
		return false, err
	}

	return true, nil
}

func (r *Lock) GetLock(s *terraform.State) (terraform.LockInfo, error) {
	return r.getLock(s)
}

func (r *Lock) setLock(s *terraform.State) error {
	ctx := context.Background()

	conn, err := r.pool.GetContext(ctx)
	if err != nil {
		return err
	}

	defer func() { _ = conn.Close() }()

	rawLock, err := json.Marshal(s.Lock)
	if err != nil {
		return err
	}

	lockString := base64.StdEncoding.EncodeToString(rawLock)

	args := redigo.Args{s.ID, lockString, "NX"}
	if r.expiry > 0 {
		args = args.Add("PX", r.expiry.Milliseconds())
	}

	reply, err := redigo.String(conn.Do("SET", args...))
	if err != nil {
		return err
	}

	if reply != "OK" {
		return fmt.Errorf("could not set lock for id %s", s.ID)
	}

	return nil
}

func (r *Lock) getLock(s *terraform.State) (terraform.LockInfo, error) {
	ctx := context.Background()

	conn, err := r.pool.GetContext(ctx)
	if err != nil {
		return terraform.LockInfo{}, err
	}

	defer func() { _ = conn.Close() }()

	value, err := redigo.String(conn.Do("GET", s.ID))
	if err != nil {
		return terraform.LockInfo{}, err
	}

	rawLock, err := base64.StdEncoding.DecodeString(value)
	if err != nil {
		return terraform.LockInfo{}, err
	}

	var lock terraform.LockInfo

	if err := json.Unmarshal(rawLock, &lock); err != nil {
		return terraform.LockInfo{}, err
	}

	return lock, nil
}

func (r *Lock) deleteLock(s *terraform.State) error {
	ctx := context.Background()

	conn, err := r.pool.GetContext(ctx)
	if err != nil {
		return err
	}

	defer func() { _ = conn.Close() }()

	count, err := redigo.Int(conn.Do("DEL", s.ID))
	if err != nil {
		return err
	}

	if count != 1 {
		return fmt.Errorf("deleted %d redis keys while unlocking id %s", count, s.ID)
	}

	return nil
}
