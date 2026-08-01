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

## Request Flows

Step-by-step for each operation, down to where encryption, decryption, and the actual lookups happen. No function or type names, just what occurs and in what order.

### List (pagination)

```
Client sends: page number, page size, optional status filter
        │
        ▼
Query records table:
  WHERE status = filter (if given)
  ORDER BY created_at DESC
  LIMIT page size OFFSET (page - 1) * page size
        │
        ▼
Run a separate COUNT query with the same filter, for total pages
        │
        ▼
Collect the encryption key ID stored on each returned row
        │
        ▼
Split those key IDs into: already held in memory / not held in memory
        │
        ▼
For the ones not in memory:
  query the key table WHERE id IN (those key IDs)   ← one query, not one per row
        │
        ▼
For each key row found:
  already destroyed, or nothing stored? ──yes──► skip it, that record stays undecrypted
        │no
        ▼
  decrypt the stored wrapped key using the master key
  (this step also checks the wrapped key hasn't been tampered with, fails if so)
        │
        ▼
  keep the now-plain key in memory for a while, so the next page reusing
  the same customer's key skips this step entirely
        │
        ▼
For every record in the page, using its (now available) key:
  for each sensitive field on that record:
    derive a field-specific key from the record's key
        │
        ▼
    decrypt that field's stored ciphertext with the field-specific key
    (this also checks the ciphertext hasn't been tampered with, fails if so)
        │
        ▼
Write one audit log row: actor, "decrypt", how many records were just decrypted
        │
        ▼
Return the page (decrypted fields) + total count
```

One page load means one records query, one batched key query, and a small burst of decrypt operations, never a decrypt-then-query loop per row.

### Search by email or phone

```
Client sends: a raw email or phone string
        │
        ▼
Normalize it:
  email → trim spaces, lowercase
  phone → strip everything but digits, normalize the country code prefix
        │
        ▼
Compute a keyed hash of the normalized value, using the currently active search key
        │
        ▼
Query records table:
  email → WHERE email search hash = the computed hash
          OR previous-generation email search hash = a hash computed with the
          previous search key (covers an in-progress key rotation)
  phone → WHERE phone search hash = the computed hash
        │
        ▼
No row returned? ──yes──► Return not found
        │no
        ▼
Take the matching row's key ID, get its key the same way List does
(memory first, key table if not cached, decrypt the wrapped key)
        │
        ▼
For each sensitive field on that row: derive its field-specific key,
decrypt the stored ciphertext (tamper-checked, same as above)
        │
        ▼
Normalize the just-decrypted email/phone the same way the input was normalized,
then compare it character-for-character against what the client sent
        │
        ▼
Doesn't match? ──yes──► treat as not found (a hash collision, effectively never happens)
        │no
        ▼
Write one audit log row: actor, "search", 1 record
        │
        ▼
Return the record
```

The hash comparison happens twice: once inside the database query (cheap, no decryption needed), once again in plain text after decrypting, as a safety net against the hash ever matching two different values.

### Create

```
Client sends: full name, email, phone, address, date of birth (all as plain text)
        │
        ▼
Normalize email and phone exactly like search does
        │
        ▼
Compute the email's keyed hash, query records table WHERE email search hash = it
        │
        ▼
Found an existing row? ──yes──► Reject: email already registered
        │no
        ▼
Generate a brand new random encryption key, just for this one record
        │
        ▼
Encrypt that new key using the master key, insert it into the key table,
keep the ID it was given
        │
        ▼
For each sensitive field (name, email, phone, address, date of birth):
  derive a field-specific key from the new record key
        │
        ▼
  encrypt the field's plain text with a fresh random nonce, and bind the
  result to this record's own ID (so it can never be copied onto another row)
        │
        ▼
Compute the keyed hash for email (this one must stay unique) and for phone
        │
        ▼
Insert one new row: the encrypted fields, both hashes, the key ID, status,
timestamps
        │
        ▼
Write one audit log row: actor, "encrypt", 1 record
        │
        ▼
Return the record as plain text (already in memory, no decrypt needed)
```

### Update

```
Client sends: a record ID and only the fields being changed
        │
        ▼
Query records table WHERE id = that ID
        │
        ▼
Not found? ──yes──► Return not found
        │no
        ▼
Is email one of the changed fields? ──no──────────────────────┐
        │yes                                                  │
        ▼                                                      │
Normalize the new email, compute its keyed hash,                │
query WHERE email search hash = it                              │
        │                                                      │
        ▼                                                      │
Found, belonging to someone else? ──yes──► Reject: conflict     │
        │no                                                    │
        ▼                                                      │
Merge the incoming changes into the loaded record ◄─────────────┘
        │
        ▼
Look up this record's own key in the key table
(the same key made back at create time, no new key is made)
        │
        ▼
For each sensitive field: derive its field-specific key,
encrypt with a brand new random nonce, replacing the old
ciphertext entirely, even for fields that didn't change
        │
        ▼
Recompute the keyed hashes for email and phone
        │
        ▼
Save the row: UPDATE records table WHERE id = that ID
        │
        ▼
Write one audit log row: actor, "encrypt", 1 record
        │
        ▼
Return the updated record
```

Every field gets re-encrypted on update, not just the ones that changed, because it's already re-deriving keys and touching the row anyway.

### Shred (delete)

```
Client sends: a record ID
        │
        ▼
Query records table WHERE id = that ID, just enough to read its key ID
        │
        ▼
Not found? ──yes──► Return not found
        │no
        ▼
Update the key table WHERE id = that key ID:
  status = destroyed, stored wrapped key = removed
        │
        ▼
Write one audit log row: actor, "shred", 1 record
        │
        ▼
Return success
```

Nothing in the records table changes. The next time anyone queries this record, the key lookup step above (in List or Search) finds status = destroyed, skips the unwrap and decrypt steps entirely, and that record's fields simply come back empty.
