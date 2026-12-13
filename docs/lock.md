# Lock Backends

The lock backend takes care of locking a specific state file, so that only one Terraform entity can access and change it in a given time.

## Local Map

This is the simplest implementation by using a local Golang map and doesn't require any configuration. It works fine for a standalone, single-instance Terraform backend server, but doesn't scale. Also if the Terraform backend server crashes, the lock information will be lost.

### Config

Set `LOCK_BACKEND` to `local`.

## Redis

This backend uses an external Redis server to lock the states. It's scalable and can be used also with multiple Terraform backend server instances.

### Config

Set `LOCK_BACKEND` to `redis`.

Make sure that the [Redis client](clients.md#redis-client) is set up properly.

| Environment Variable | Type     | Default | Description                                                                     |
|----------------------|----------|---------|---------------------------------------------------------------------------------|
| LOCK_REDIS_EXPIRY    | duration | `0`     | Time after which a state lock expires, e.g. `24h`. By default, it never expires |

The lock of a crashed run stays until it's removed with `terraform force-unlock`. With `LOCK_REDIS_EXPIRY`, it's removed automatically after that time. Terraform doesn't renew its lock though: a run that takes longer loses its lock and can't save its state, and another run can change the same state. So set it higher than your longest run takes.

## Postgres

This backend uses an external Postgres server to lock the states. It's scalable and can be used also with multiple Terraform backend server instances.

### Config

Set `LOCK_BACKEND` to `postgres`.

| Environment Variable | Type   | Default | Description                           |
|----------------------|--------|---------|---------------------------------------|
| LOCK_POSTGRES_TABLE  | string | `locks` | The table name used for storing locks |

Make sure that the [Postgres client](clients.md#postgres-client) is set up properly.
