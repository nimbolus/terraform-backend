# Terraform Backend Server

A state backend server which implements the Terraform HTTP backend API with plugable modules for authentication, storage, locking and state encryption.

> :warning: **Disclaimer**: This code is in an early development state and not tested extensively for bugs and security issues. If you find some, please raise an issue or merge request.

Supported authentication methods:

- HTTP basic auth
- JSON Web Tokens

Supported storage backends:

- local file system
- S3
- Postgres

Supported lock backends:

- local map
- Redis
- Postgres

Supported KMS (encryption) backends:

- local AES key
- AES from HashiCorp Vault Key/Value store (v2)
- HashiCorp Vault Transit engine

## Deployment

Run locally for development:

```sh
LOG_LEVEL=debug go run cmd/terraform-backend.go
```

or use [docker-compose](./docker-compose.yml):

```sh
docker-compose up -d
```

Upgrading from a version before v0.3.0 needs downtime and a migration of the stored states, see
[docs/migration.md](./docs/migration.md).

### Default settings

The following table describes the default configuration, although the backend server will run with these values, it's not scalable and therefore only for testing purposes.

| Environment Variable | Type   | Default     | Description                                                                                                          |
|----------------------|--------|-------------|----------------------------------------------------------------------------------------------------------------------|
| LOG_LEVEL            | string | `info`      | Log level (options are: `fatal`, `info`, `warning`, `debug`, `trace`)                                                |
| LOG_BODIES           | bool   | `false`     | Log request and response bodies at `trace` level. They contain decrypted states, so only enable it for debugging     |
| LISTEN_ADDR          | string | `:8080`     | Address the HTTP server listens on                                                                                   |
| TLS_KEY              | string | --          | Path to TLS key file for listening with TLS (HTTP if neither is set, startup fails if only one of both is set)       |
| TLS_CERT             | string | --          | Path to TLS certificate file for listening with TLS (HTTP if neither is set, startup fails if only one is set)       |
| MAX_BODY_SIZE        | int    | `104857600` | Maximum request body size in bytes (100 MiB), larger requests are rejected with `413`                                |
| SHUTDOWN_TIMEOUT     | string | `25s`       | Time for running requests to finish on `SIGINT` or `SIGTERM`. Docker kills the container after 10s by default        |
| STORAGE_BACKEND      | string | `fs`        | Module for state file storage (checkout [docs/storage.md](./docs/storage.md) for other options)                      |
| STORAGE_FS_DIR       | string | `./states`  | File system directory for `fs` storage module to store state files                                                   |
| KMS_BACKEND          | string | `local`     | Module used for encryption (checkout [docs/kms.md](./docs/kms.md) for other options)                                 |
| KMS_KEY              | string | --          | Key for `local` KMS module. If neither this nor KMS_KEY_FILE is defined, the server will generate a new one and exit |
| KMS_KEY_FILE         | string | --          | file containing the value for KMS_KEY, will take precedence.                                                         |
| LOCK_BACKEND         | string | `local`     | Module used for locking the state (checkout [docs/lock.md](./docs/lock.md) for other options)                        |
| AUTH_BASIC_ENABLED   | bool   | `true`      | HTTP basic auth is enabled by default (checkout [docs/auth.md](./docs/auth.md) for other options)                    |
| FORCE_UNLOCK_ENABLED | bool   | `true`      | Force-unlock feature enables the native Terraform behavior which unlocks the state even if no lock id was sent       |

Trailing newlines are removed from secrets that are read from a file with a `*_FILE` variable. Other whitespace is kept.

## Usage

The path to the state is: `/state/<project-id>/<state-name>`.

A `DELETE` of a locked state is rejected with `423 Locked`, unless the request sends the ID of the current lock as `?ID=<lock-id>`. The deletion also removes the lock.

### Example Terraform backend configuration

```hcl
terraform {
  backend "http" {
    address        = "http://localhost:8080/state/project1/example"
    lock_address   = "http://localhost:8080/state/project1/example"
    unlock_address = "http://localhost:8080/state/project1/example"
    username       = "basic"
    password       = "some-random-secret"
  }
}
```

`lock_address` and `unlock_address` are required: the server rejects writes to a state that isn't locked, so runs with
`-lock=false` can only read.

For more information about username and password checkout [docs/auth.md](./docs/auth.md)

## Tests

Run unit tests:

```sh
go test ./...
```

For running integration tests a few dependencies need to be started first:

```sh
docker-compose up -d --wait redis postgres minio openbao openbao-init keystone
```

Wait for initialization (especially keystone needs some time) and then run integration tests:

```sh
INTEGRATION_TEST=true go test ./... -count=1
```
