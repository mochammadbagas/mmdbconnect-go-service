# System Architecture & Design Principles

**Document Type:** Core Architectural Reference & Engineering Standards
**Target Audience:** Software Engineers, Backend Developers, and System Architects
**Standard:** Enterprise Clean Architecture, Dependency Inversion, Domain-Driven Design (DDD)

---

## 1. Architectural Philosophy

The **mmdbconnect go service** is structured around the principles of **Clean Architecture**. The primary objective is separation of concerns: isolating core business rules from delivery mechanisms (HTTP/REST), external infrastructure (MySQL, S3, Resend), and third-party frameworks.

```text
               +---------------------------------------+
               |             HTTP Delivery             |
               |       (Chi Router, Middleware)        |
               +-------------------+-------------------+
                                   |
                                   v
               +-------------------+-------------------+
               |            Controllers                |
               |        (internal/handlers)            |
               +-------------------+-------------------+
                                   | (Service Interface)
                                   v
               +-------------------+-------------------+
               |           Domain Logic                |
               |         (internal/service)            |
               +---------+-------------------+---------+
                         |                   |
    (Storage Interface)  |                   | (Repository Interface)
                         v                   v
               +---------+---------+   +-----+---------+
               | Pluggable Storage |   |  Repository   |
               |   & Mailer SDK    |   |  (SQLC/MySQL) |
               +-------------------+   +---------------+
```

### Key Architectural Tenets:

1. **Independent of Frameworks**: Business logic does not import Chi, HTTP headers, or request contexts. It can be consumed by CLI tools, gRPC handlers, or background jobs without modification.
2. **Testable in Isolation**: Business rules can be validated with unit tests using in-memory mock repositories without spinning up a live MySQL instance or external network connections.
3. **Independent of Database**: Repositories expose Go interfaces. The underlying persistence mechanism (MySQL via SQLC) can be refactored without altering services.
4. **Compile-Time Type Safety**: ORMs using runtime reflection are avoided in favor of **SQLC**, which compiles raw SQL into strongly-typed Go methods.

---

## 2. Layer-by-Layer Responsibilities

### 2.1. Composition Root (`cmd/server/main.go`)

- **Single Responsibility**: Bootstrap and wire all application dependencies.
- Instantiates database connection pools, repositories, services, and HTTP handlers.
- Mounts routes and middleware chains.
- Spawns background workers with graceful shutdown contexts (`sync.WaitGroup`):
  - **Token Pruning Worker**: Executes every 24 hours to clean up expired sessions and auth tokens.
  - **Article Publisher Worker**: Executes every 1 minute to transition scheduled articles (`scheduled_at <= NOW()`) into `published`.
  - **Analytics Aggregator & Pruning Worker**: Executes every 1 hour to aggregate daily engagement metrics via SARGable range scans and prune raw event rows older than 30 days in bounded batches of 5,000 rows to prevent table lock contention.
- Registers deep health and readiness probes (`/health`, `/health/live`, `/health/ready`) integrated with database connectivity pinging.
- Manages graceful shutdown via operating system signal trapping (`SIGINT`, `SIGTERM`).

### 2.2. HTTP Presentation Layer (`internal/handlers/`)

- **Single Responsibility**: Protocol mediation between HTTP and domain logic.
- Decodes JSON request bodies, URL query parameters, and route parameters (`chi.URLParam`).
- Triggers DTO validation via `input.Validate()`.
- Maps domain sentinel errors into semantic HTTP status codes (`400`, `401`, `403`, `404`, `409`, `422`, `500`).
- Emits standardized JSON responses using `utils.JSON()`, `utils.Error()`, and `utils.PaginatedResponse`.
- Executes post-action side effects (such as invoking asynchronous file deletions on obsolete avatar images).

### 2.3. Domain & Service Layer (`internal/service/`)

- **Single Responsibility**: Enforcement of business invariants, data transformation, and domain orchestration.
- Generates entity ULIDs (`utils.NewULID()`).
- Coordinates cryptographic operations (Argon2id password hashing, token generation, pseudonymized visitor hashing).
- Cleans HTML payloads against XSS attacks using `bluemonday` UGC Policy and parses DOM nodes to track embedded media IDs.
- Orchestrates multi-step workflows (e.g., registering an account, creating an auth token, and dispatching a verification email via the mailer interface).
- Enforces system security rules, such as Refresh Token Rotation (RTR), reuse detection, the **Super Admin Safeguard**, and referential media in-use protections.
- Emits strongly-typed sentinel errors (e.g., `ErrNotFound`, `ErrDuplicate`, `ErrUnauthorized`, `ErrMediaInUse`, `ErrArticleCategoryHasArticles`).

### 2.4. Data Access Layer (`internal/repository/`)

- **Single Responsibility**: Data persistence and retrieval abstraction.
- Exposes clean interfaces consumed by the service layer.
- Implements queries using **SQLC** generated structs (`internal/repository/sqlc`).
- Handles complex dynamic SQL queries with parameter binding (e.g., administrator user listings with multi-role filters and keyword search).
- Translates driver-specific database errors (e.g., MySQL error code 1062 for unique constraint violations) into standardized repository errors (`ErrDuplicate`).

---

## 3. Error Handling Architecture

The application categorizes errors into two distinct pipelines:

```text
                    Error Encountered
                            │
            ┌───────────────┴───────────────┐
            ▼                               ▼
 [ Validation Errors ]             [ Domain Errors ]
 (Multi-Input Validation)        (Service Sentinel Errors)
            │                               │
            ▼                               ▼
 utils.ValidationError(w, err)        errors.Is(err, target)
            │                               │
            ▼                               ▼
   HTTP 400 Bad Request               Semantic HTTP Status:
   {                                  ├── 401 Unauthorized
     "code": "VALIDATION_FAILED",     ├── 403 Forbidden
     "error": "validation failed",    ├── 404 Not Found
     "message": "validation failed",  └── 409 Conflict
     "errors": { ... }                (All output unified JSON)
   }
```

### 3.1. Unified Error Envelope & Domain Sentinel Errors

Services define exported package-level sentinel errors:

```go
var (
    ErrUserNotFound               = errors.New("user not found")
    ErrUsernameExists             = errors.New("username already exists")
    ErrCannotDeleteLastSuperAdmin = errors.New("cannot delete the last active super admin")
)
```

Handlers evaluate errors using standard Go `errors.Is` and return unified, structured error envelopes:

```go
if errors.Is(err, service.ErrUserNotFound) {
    utils.ErrorCode(w, http.StatusNotFound, "USER_NOT_FOUND", err.Error())
    return
}
if errors.Is(err, service.ErrCannotDeleteLastSuperAdmin) {
    utils.ErrorCode(w, http.StatusForbidden, "CANNOT_DELETE_LAST_SUPER_ADMIN", err.Error())
    return
}
```

Every application error returns a production-grade envelope with a machine-readable `code` alongside human-readable `error` and `message` properties:

```json
{
  "code": "EMAIL_ALREADY_EXISTS",
  "error": "email is already registered",
  "message": "email is already registered"
}
```

If an endpoint does not specify an explicit code, `utils.Error(w, status, message)` automatically maps the HTTP status to a standard error code (`BAD_REQUEST`, `UNAUTHORIZED`, `FORBIDDEN`, `NOT_FOUND`, `CONFLICT`, `RATE_LIMIT_EXCEEDED`, `INTERNAL_SERVER_ERROR`), guaranteeing that 100% of error responses carry a machine-readable code.

Global Chi router 404 (Not Found) and 405 (Method Not Allowed) handlers are configured to emit identical JSON envelopes instead of plain-text responses:

```json
{
  "code": "NOT_FOUND",
  "error": "endpoint not found",
  "message": "endpoint not found"
}
```

#### Application-Level Error Codes Dictionary

| Code                                 | HTTP Status               | Description / Trigger Scenario                                                  |
| :----------------------------------- | :------------------------ | :------------------------------------------------------------------------------ |
| `TOKEN_REQUIRED`                     | 401 Unauthorized          | Missing or malformed `Authorization: Bearer <token>` header                     |
| `INVALID_OR_EXPIRED_TOKEN`           | 401 Unauthorized          | JWT access token is invalid, signature mismatch, or expired                     |
| `INVALID_CREDENTIALS`                | 401 Unauthorized          | Incorrect email or password during login                                        |
| `TOKEN_EXPIRED`                      | 401 Unauthorized          | Refresh token expired during token rotation                                     |
| `TOKEN_REUSED`                       | 401 Unauthorized          | Refresh token reuse detected (session hijacking mitigation)                     |
| `UNAUTHORIZED`                       | 401 Unauthorized          | Generic authentication failure fallback                                         |
| `INSUFFICIENT_PERMISSIONS`           | 403 Forbidden             | Authenticated user lacks the required RBAC role or permission                   |
| `ACCOUNT_INACTIVE`                   | 403 Forbidden             | Account status is `inactive` or `suspended`                                     |
| `CANNOT_DELETE_LAST_SUPER_ADMIN`     | 403 Forbidden             | Invariant safeguard preventing deletion of the last Super Admin                 |
| `CANNOT_DEACTIVATE_LAST_SUPER_ADMIN` | 403 Forbidden             | Safeguard preventing deactivation of the last Super Admin                       |
| `CANNOT_DEMOTE_LAST_SUPER_ADMIN`     | 403 Forbidden             | Safeguard preventing revoking Super Admin role from the last holder             |
| `CANNOT_DELETE_SYSTEM_ROLE`          | 403 Forbidden             | Protected system roles (`super_admin`, `admin`, `user`) cannot be deleted       |
| `NOT_FOUND`                          | 404 Not Found             | Route endpoint not found or generic record missing                              |
| `USER_NOT_FOUND`                     | 404 Not Found             | Requested user ID does not exist in the database                                |
| `ARTICLE_CATEGORY_NOT_FOUND`         | 404 Not Found             | Requested article category ID or slug does not exist                            |
| `ARTICLE_TAG_NOT_FOUND`              | 404 Not Found             | Requested article tag ID or slug does not exist                                 |
| `ARTICLE_NOT_FOUND`                  | 404 Not Found             | Requested article ID or slug does not exist / not published                     |
| `ROLE_NOT_FOUND`                     | 404 Not Found             | Requested role ID does not exist                                                |
| `PERMISSION_NOT_FOUND`               | 404 Not Found             | Requested permission ID does not exist                                          |
| `SETTING_KEY_NOT_FOUND`              | 404 Not Found             | Requested setting key is not in the supported allowlist                         |
| `CONFLICT`                           | 409 Conflict              | Generic uniqueness constraint violation                                         |
| `EMAIL_ALREADY_EXISTS`               | 409 Conflict              | User registration or email update with an existing email                        |
| `USERNAME_ALREADY_EXISTS`            | 409 Conflict              | User registration or username update with an existing username                  |
| `ARTICLE_CATEGORY_SLUG_EXISTS`       | 409 Conflict              | Article category creation or update with an existing URL slug                   |
| `ARTICLE_CATEGORY_IN_USE`            | 409 Conflict              | Article category deletion blocked because articles reference it                 |
| `ARTICLE_TAG_SLUG_EXISTS`            | 409 Conflict              | Article tag creation or update with an existing URL slug                        |
| `SLUG_EXISTS`                        | 409 Conflict              | Article creation or update with an existing URL slug                            |
| `ROLE_NAME_EXISTS`                   | 409 Conflict              | Role creation with an existing system name                                      |
| `PERMISSION_NAME_EXISTS`             | 409 Conflict              | Permission creation with an existing resource-action name                       |
| `EMAIL_ALREADY_VERIFIED`             | 409 Conflict              | Resending verification for an already verified email                            |
| `INVALID_ID`                         | 400 Bad Request           | Route parameter or payload ID is not a valid 26-character Crockford Base32 ULID |
| `INCORRECT_PASSWORD`                 | 400 Bad Request           | Current or confirmation password does not match user's password                 |
| `SAME_EMAIL`                         | 400 Bad Request           | Requested new email is identical to the current account email                   |
| `MEDIA_NOT_FOUND`                    | 400 Bad Request           | Referenced `featured_image_id` or `og_image_id` does not exist                  |
| `BAD_REQUEST`                        | 400 Bad Request           | Malformed JSON body or invalid route parameter                                  |
| `RATE_LIMIT_EXCEEDED`                | 429 Too Many Requests     | IP rate limit exceeded (e.g. max 10 auth requests/min)                          |
| `METHOD_NOT_ALLOWED`                 | 405 Method Not Allowed    | HTTP method is not allowed for the requested endpoint                           |
| `INTERNAL_SERVER_ERROR`              | 500 Internal Server Error | Unhandled server error or unexpected infrastructure failure                     |
| `MAINTENANCE_MODE`                   | 503 Service Unavailable   | Public traffic blocked while `maintenance_mode` setting is enabled              |

### 3.2. Multi-Input Field Validation

Instead of failing immediately on the first invalid field, every input DTO evaluates all constraints and compiles them into a structured `ValidationErrors` map containing machine-readable error codes and human-readable messages:

```go
type FieldError struct {
    Code    string `json:"code"`
    Message string `json:"message"`
}

type ValidationErrors map[string]FieldError
```

When errors exist, `utils.ValidationError(w, err)` formats the response into a structured JSON payload:

```json
{
  "code": "VALIDATION_FAILED",
  "error": "validation failed",
  "message": "validation failed",
  "errors": {
    "username": {
      "code": "TOO_SHORT",
      "message": "username must be 3-30 characters long"
    },
    "email": {
      "code": "INVALID_EMAIL",
      "message": "invalid email format"
    }
  }
}
```

> [!NOTE]
> For the complete master dictionary of field-level validation rules and machine error codes, see [Response Envelope & Standard Error Codes](../frontend/response_and_error_codes.md).

---

## 4. Entity Identity: Why ULID?

All primary keys and relational foreign keys use **ULID (Universally Unique Lexicographically Sortable Identifier)** stored as `CHAR(26)`.

| Metric                         | Sequential Integer (Auto-Increment) | Random UUID (UUIDv4)      | ULID (Adopted)                         |
| :----------------------------- | :---------------------------------- | :------------------------ | :------------------------------------- |
| **URL Enumeration Security**   | Vulnerable to scraping              | Secure                    | Secure (80-bit random tail)            |
| **B-Tree Index Fragmentation** | Optimal (Monotonic append)          | Severe random page splits | Optimal (Monotonic 48-bit time prefix) |
| **Decentralized Generation**   | Impossible (Requires DB lock)       | Supported                 | Supported (Client/App-side)            |
| **Sorting**                    | Numeric                             | Unordered                 | Chronological (`ORDER BY id DESC`)     |
| **JavaScript Client Safety**   | Truncates over $2^{53} - 1$         | String safe               | String safe (`CHAR(26)`)               |

---

## 5. Database Connection Pooling Best Practices

The database connection is managed via `internal/database/database.go` with enterprise production configurations:

```go
// Connection Pool tuning
db.SetMaxIdleConns(10)               // Retains idle connections ready for instant reuse
db.SetMaxOpenConns(100)              // Caps total concurrent connections to prevent DB exhaustion
db.SetConnMaxLifetime(time.Hour)     // Refreshes stale connections gracefully
db.SetConnMaxIdleTime(10 * time.Minute) // Closes idle connections before remote dropouts
```

All migrations are run sequentially on startup using `golang-migrate` embedded into the Go binary (`//go:embed`), guaranteeing zero schema drift across environments.

### 5.1. High-Performance Composite Indexes

To ensure high-throughput execution under high-volume database loads, baseline schema `000001_init_schema.up.sql` establishes covering and composite B-tree indexes:

- `idx_articles_status_published`: Indexes `(status, deleted_at, published_at)` to accelerate public article queries avoiding filesort and table scans.
- `idx_analytics_article_date`: Indexes `(article_id, created_at)` and `idx_analytics_created_at` on raw visitor events enabling high-speed bounded batch deletions during the 30-day retention pruning job.
- `uq_article_daily_date`: Unique composite index `(article_id, analytics_date)` on aggregated daily analytics metrics to optimize SARGable date range queries.

---

## 6. Background Concurrency & Worker Lifecycle

The platform implements an in-process, Zero-Redis background task execution model using native Go concurrency primitives (`goroutines`, `time.Ticker`, `sync.WaitGroup`, and context cancellation):

```text
[ Composition Root (cmd/server/main.go) ]
               │
               ├──► Token Cleanup Worker (Every 24 Hours)
               ├──► Article Publisher Worker (Every 1 Minute)
               └──► Daily Analytics Aggregator & 30-Day Retention Pruner (Every 1 Hour)
```

Each worker runs in an independent goroutine listening to `ctx.Done()`. During operating system termination (`SIGINT`, `SIGTERM`), `main.go` triggers context cancellation and awaits `workersWg.Wait()`, ensuring in-flight database transactions finish cleanly before the process exits.

For full architectural details, see [docs/backend/background_workers.md](../backend/background_workers.md).

---

## 7. In-Memory Permission Caching & Instant Eviction

To eliminate redundant database joins on high-throughput administrative endpoints:

- Granular user permissions are cached in-memory in a thread-safe `sync.Map` with a 1-minute TTL.
- Whenever an administrator modifies role assignments (`AssignUserRoles`) or permission bindings (`AssignPermissionsToRole`), the cache for affected users is evicted immediately via `middleware.ClearUserPermissionCache`.

For comprehensive details on authentication and authorization safeguards, see [docs/overview/security_and_rbac.md](security_and_rbac.md).
