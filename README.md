# Encrypt go

Encrypt data at rest without losing the ability to search or delete it.

A Go service that stores PII in PostgreSQL encrypted at the application level (never in plaintext, never decryptable by the database itself), while still supporting exact-match search and a real "delete this person's data" operation.

## Features

- **Encryption at rest**: every PII field is encrypted before it touches the database. A direct `SELECT *` from Postgres only ever returns ciphertext.
- **Search without decrypting everything**: exact-match lookup (by email, by phone) works through a keyed search index, not by decrypting and scanning every row.
- **Per-record encryption key**: each record gets its own key, so destroying one person's data doesn't affect anyone else's.
- **Crypto-shredding**: "deleting" a record destroys its encryption key. The row can stay for audit purposes, but its content becomes permanently unreadable, no matter how many backups exist.
- **Audit log**: every encrypt/decrypt/search/shred operation is recorded (who, what, how many records) without ever logging the actual data.
- **Column classification enforced by tests**: every sensitive column must be registered with its treatment (encrypted, searchable, or plaintext) or the build fails.

## Tech Stack

- [Go](https://go.dev/) 1.25
- [Gin](https://github.com/gin-gonic/gin): HTTP web framework
- [GORM](https://gorm.io/) + PostgreSQL: ORM & database
- [golang-migrate](https://github.com/golang-migrate/migrate): database migrations
- Standard library `crypto/aes`, `crypto/cipher`, `crypto/hmac` + `golang.org/x/crypto/hkdf`: encryption primitives (no third-party crypto library)

## Prerequisites

- Go 1.25+
- PostgreSQL

## Getting Started

1. **Copy the environment file and fill in the config:**

   ```bash
   cp .env-example .env
   ```

   | Group         | Variable                                                                                                     | Description                            |
   | ------------- | ------------------------------------------------------------------------------------------------------------ | -------------------------------------- |
   | Application   | `APP_NAME`, `APP_ENV`, `APP_PORT`, `APP_GIN_MODE`                                                            | Basic app config (default port `8080`) |
   | Database      | `DB_HOST`, `DB_PORT`, `DB_USER`, `DB_PASSWORD`, `DB_NAME`, `DB_TIMEZONE`                                     | PostgreSQL connection                  |
   | Database Pool | `DB_MAX_IDLE_CONNS`, `DB_MAX_OPEN_CONNS`, `DB_MAX_IDLE_CONNS_IN_MINUTES`, `DB_MAX_LIFETIME_CONNS_IN_MINUTES` | Connection pool settings               |
   | Crypto        | `KMS_PROVIDER`, `LOCAL_KEK_HEX`, `BIDX_KEYS`, `BIDX_ACTIVE`                                                  | Encryption keys, see below             |

   Generate the crypto keys with:

   ```bash
   openssl rand -hex 32   # use for LOCAL_KEK_HEX
   openssl rand -hex 32   # use for BIDX_KEYS=1:<this>
   ```

   `KMS_PROVIDER=local` keeps the key in process memory and is refused at boot if `APP_ENV=production` — it's only meant for local development.

2. **Install dependencies:**

   ```bash
   go mod download
   ```

3. **Run migrations:**

   ```bash
   go run . --migration=true --exec=up
   ```

   Other available variants:
   - `--exec=down`: roll back one migration
   - `--exec=fresh`: roll back everything, then migrate from scratch
   - `--exec=create --fileName=<name>`: create a new migration file

4. **Seed example data (optional):**

   ```bash
   go run . --seed=true --target=CustomerSeeder
   ```

   Inserts a few example records from `seeder/files/customers.json` through the real create path, so encryption and search indexing actually get exercised.

5. **Run the server:**

   ```bash
   go run .
   ```

   The server listens on the port set by `APP_PORT` (default `8080`).

## API Endpoints

| Method | Path                                    | Description                                     |
| ------ | --------------------------------------- | ----------------------------------------------- |
| GET    | `/health`                               | Health check                                    |
| GET    | `/api/v1/customers`                     | List records (paginated)                        |
| GET    | `/api/v1/customers/:id`                 | Get a single record                             |
| GET    | `/api/v1/customers/search?email=`       | Exact search by email                           |
| GET    | `/api/v1/customers/search/phone?phone=` | Exact search by phone                           |
| POST   | `/api/v1/customers`                     | Create a record                                 |
| PUT    | `/api/v1/customers/:id`                 | Update a record                                 |
| POST   | `/api/v1/customers/:id/shred`           | Permanently destroy the record's encryption key |

These endpoints are not behind auth in this project (no login/auth flow is wired up).

### Create example

```bash
curl -X POST http://localhost:8080/api/v1/customers \
  -H "Content-Type: application/json" \
  -d '{"full_name":"Budi Santoso","email":"budi@example.com","phone":"081234567890"}'
```

## Testing

```bash
go test ./...
```

## Project Structure

```
domain/customer/  Business logic: dtos, interfaces, repositories (query/store split), services
entities/         GORM entity structs (encrypted record, encryption key registry, audit log)
infrastructure/   config, database, middleware, exceptions, singleton, utils, validators
infrastructure/crypto/  Encryption engine: AES-256-GCM, key management, search index, audit logging
policy/           Column classification registry, enforced by a test
migration/        SQL migration files and runner (golang-migrate)
presentation/     HTTP layer: controllers and routing (Gin)
seeder/           JSON-driven database seeder
```

## How it works, briefly

Two separate values are stored per sensitive field: an encrypted value (reversible, but different every time even for the same input) and a search index value (irreversible, but the same every time for the same input). The first lets you get the real data back; the second lets the database find a matching row without ever decrypting anything. Neither one alone can do both jobs, that split is intentional, not duplication.
