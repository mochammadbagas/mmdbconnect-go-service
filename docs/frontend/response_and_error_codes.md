# Response Envelope & Standard Error Codes

**Document Type:** API Specification & Client Error Handling Reference
**Target Audience:** Frontend Developers, Mobile Engineers, QA Automation, and Integration Partners
**Status:** Production Standard

---

## 1. Unified Response Envelope Standard

All API endpoints return JSON responses with standardized envelope schemas.

### 1.1 Single Resource Response

Successful operations returning a single object wrap the payload inside the `data` field:

```json
{
  "data": {
    "id": "01ARZ3NDEKTSV4RRFFQ69G5FAV",
    "username": "johndoe",
    "email": "john@example.com",
    "role": "admin",
    "created_at": "2026-11-20T10:00:00Z",
    "updated_at": "2026-11-20T10:00:00Z"
  }
}
```

### 1.2 Paginated Resource Collection

Collections with pagination wrap the array in `data` and append metadata in `pagination`:

```json
{
  "data": [
    {
      "id": "01ARZ3NDEKTSV4RRFFQ69G5FAV",
      "title": "Scaling Go REST APIs",
      "slug": "scaling-go-rest-apis",
      "status": "published"
    }
  ],
  "pagination": {
    "page": 1,
    "limit": 20,
    "total_items": 142,
    "total_pages": 8,
    "has_next": true,
    "has_prev": false
  }
}
```

### 1.3 Action Confirmation / Empty Success

Operations such as deletion or verification confirmation that do not return an entity return a structured confirmation message:

```json
{
  "message": "article deleted successfully"
}
```

---

## 2. Standard Error Envelope

Every error response across domain validation, authentication, authorization, and unexpected failures follows a uniform contract:

```json
{
  "code": "STRING_IDENTIFIER",
  "error": "human-readable error description",
  "message": "human-readable error description",
  "errors": {}
}
```

### Multi-Field Validation Error Schema (HTTP 400)

When payload validation fails (`input.Validate()`), the response aggregates all validation failures without early return:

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
    },
    "password": {
      "code": "TOO_SHORT",
      "message": "password must be at least 8 characters long"
    }
  }
}
```

---

## 3. Master Error Codes Directory

Frontend applications should switch on `code` rather than parsing error message strings.

### 3.1 Authentication, Authorization & User Governance (`/api/v1/auth`, RBAC, Users)

| HTTP Status        | Error `code`                         | Description / Cause                                                                    | Recommended Client Action                               |
| :----------------- | :----------------------------------- | :------------------------------------------------------------------------------------- | :------------------------------------------------------ |
| `400 Bad Request`  | `TOKEN_REQUIRED`                     | Verification or email-change confirmation token missing from query/body.               | Prompt user to supply verification token.               |
| `400 Bad Request`  | `INVALID_OR_EXPIRED_TOKEN`           | Password reset, email verification, or email change token is invalid or expired.       | Request a new verification or reset email.              |
| `400 Bad Request`  | `TOKEN_ALREADY_USED`                 | Single-use verification, reset, or email-change token has already been consumed.       | Redirect user to login or confirm existing state.       |
| `400 Bad Request`  | `EMAIL_ALREADY_VERIFIED`             | Attempted to resend verification for an already verified account.                      | Proceed directly to login.                              |
| `400 Bad Request`  | `INCORRECT_PASSWORD`                 | Current password or confirmation password is incorrect.                                | Prompt user to re-enter their current password.         |
| `400 Bad Request`  | `SAME_EMAIL`                         | Requested new email matches the user's current email address.                          | Prompt user to supply a different email address.        |
| `400 Bad Request`  | `CANNOT_DELETE_SELF`                 | Admin attempted to delete their own active account.                                    | Prevent self-deletion in admin UI.                      |
| `401 Unauthorized` | `UNAUTHORIZED`                       | Missing, malformed, or expired authentication credentials or refresh token.            | Attempt refresh via `/api/v1/auth/refresh` or re-login. |
| `401 Unauthorized` | `TOKEN_REQUIRED`                     | Missing `Authorization: Bearer <token>` header on protected routes.                    | Attach valid Bearer token or redirect to login.         |
| `401 Unauthorized` | `INVALID_OR_EXPIRED_TOKEN`           | Bearer JWT access token signature invalid or expired.                                  | Attempt refresh via `/api/v1/auth/refresh`.             |
| `401 Unauthorized` | `INVALID_CREDENTIALS`                | Incorrect email or password during login.                                              | Prompt user to verify email/password.                   |
| `401 Unauthorized` | `TOKEN_EXPIRED`                      | Refresh token has expired.                                                             | Require fresh user login.                               |
| `401 Unauthorized` | `TOKEN_REVOKED`                      | Refresh token was manually revoked.                                                    | Clear local tokens and redirect to login.               |
| `401 Unauthorized` | `TOKEN_REUSED`                       | **Security Alert**: Intercepted/revoked token was reused. All session families killed. | Clear all tokens, display security notice, force login. |
| `401 Unauthorized` | `EMAIL_NOT_VERIFIED`                 | Account has not verified email address.                                                | Display verification banner with "Resend email" action. |
| `403 Forbidden`    | `INSUFFICIENT_PERMISSIONS`           | Authenticated user lacks required RBAC permission (`resource.action`).                 | Hide forbidden UI controls or display 403 screen.       |
| `403 Forbidden`    | `FORBIDDEN`                          | Generic authorization denial fallback.                                                 | Display access denied state.                            |
| `403 Forbidden`    | `PERMISSION_VERIFICATION_FAILED`     | Server could not verify caller RBAC permissions from store.                            | Retry request or contact administrator.                 |
| `403 Forbidden`    | `ACCOUNT_INACTIVE`                   | Account status is `inactive` or `suspended`.                                           | Display account suspension message with support link.   |
| `403 Forbidden`    | `CANNOT_DELETE_LAST_SUPER_ADMIN`     | Attempted to delete the last active super admin.                                       | Display invariant error modal.                          |
| `403 Forbidden`    | `CANNOT_DEACTIVATE_LAST_SUPER_ADMIN` | Attempted to deactivate the last active super admin.                                   | Display invariant error modal.                          |
| `403 Forbidden`    | `CANNOT_DEMOTE_LAST_SUPER_ADMIN`     | Attempted to remove `super_admin` role from the last super admin.                      | Display invariant error modal.                          |
| `403 Forbidden`    | `CANNOT_DELETE_SYSTEM_ROLE`          | Attempted to delete built-in system role (`super_admin`, `admin`, `user`).             | Disable delete button for system roles.                 |

### 3.2 Request Validation, Media Upload & Route Errors

| HTTP Status              | Error `code`                 | Description / Cause                                                                         | Recommended Client Action                                           |
| :----------------------- | :--------------------------- | :------------------------------------------------------------------------------------------ | :------------------------------------------------------------------ |
| `400 Bad Request`        | `VALIDATION_FAILED`          | One or more payload fields failed constraint checks.                                        | Map `errors[field].message` to form inputs.                         |
| `400 Bad Request`        | `INVALID_ID`                 | Route parameter is not a valid 26-char Crockford Base32 ULID.                               | Validate route parameter format before dispatching.                 |
| `400 Bad Request`        | `INVALID_SLUG`               | Route slug parameter is missing or malformed.                                               | Verify URL slug parameter.                                          |
| `400 Bad Request`        | `INVALID_DATE_FORMAT`        | Analytics `start_date` or `end_date` is not in `YYYY-MM-DD` format.                         | Format query dates as `YYYY-MM-DD`.                                 |
| `400 Bad Request`        | `INVALID_DATE_RANGE`         | Analytics `start_date` is later than `end_date`.                                            | Correct date picker range before requesting.                        |
| `400 Bad Request`        | `BAD_REQUEST`                | Malformed request or invalid parameters.                                                    | Inspect payload formatting.                                         |
| `400 Bad Request`        | `INVALID_REQUEST_BODY`       | Empty or syntactically invalid JSON body.                                                   | Ensure valid non-empty JSON payload.                                |
| `400 Bad Request`        | `FILE_REQUIRED`              | Multipart upload missing required file field (`image`/`file`/`avatar`).                     | Attach file before submitting form.                                 |
| `400 Bad Request`        | `FILE_TOO_LARGE`             | Multipart image upload exceeded maximum allowed size (10MB / 2MB avatar).                   | Compress or select a smaller image.                                 |
| `400 Bad Request`        | `INVALID_FORMAT`             | Unsupported image extension (only JPG, PNG, WEBP, GIF permitted).                           | Restrict file picker to supported image types.                      |
| `400 Bad Request`        | `INVALID_MIME`               | Uploaded binary magic bytes failed authentic image MIME verification.                       | Upload an authentic image file.                                     |
| `400 Bad Request`        | `READ_ERROR`                 | Unable to read uploaded file stream header.                                                 | Retry upload or check file integrity.                               |
| `400 Bad Request`        | `MEDIA_NOT_FOUND`            | Referenced media asset (`featured_image_id`, `og_image_id`, `logo_media_id`, etc.) missing. | Select an existing media asset before saving.                       |
| `404 Not Found`          | `NOT_FOUND`                  | Route, article, or media resource does not exist.                                           | Display 404 page.                                                   |
| `404 Not Found`          | `ARTICLE_CATEGORY_NOT_FOUND` | Article category ID or slug does not exist (also `400` on invalid article FK).              | Display 404 or prompt user to select valid category.                |
| `404 Not Found`          | `ARTICLE_TAG_NOT_FOUND`      | Article tag ID or slug does not exist.                                                      | Display 404 or prompt user to select valid tag.                     |
| `404 Not Found`          | `USER_NOT_FOUND`             | Target user ULID does not exist.                                                            | Refresh user directory.                                             |
| `404 Not Found`          | `ROLE_NOT_FOUND`             | Target role ULID does not exist (`400` if supplied during user role assign).                | Refresh roles list.                                                 |
| `404 Not Found`          | `PERMISSION_NOT_FOUND`       | Target permission ULID does not exist.                                                      | Refresh permissions list.                                           |
| `404 Not Found`          | `SETTING_KEY_NOT_FOUND`      | Setting key is not in the supported allowlist.                                              | Use a valid setting key (`site_profile`, `maintenance_mode`, etc.). |
| `405 Method Not Allowed` | `METHOD_NOT_ALLOWED`         | HTTP method not permitted on this route.                                                    | Verify HTTP verb (GET/POST/PUT/DELETE).                             |
| `413 Payload Too Large`  | `PAYLOAD_TOO_LARGE`          | JSON request payload exceeded maximum allowed size (1 MB).                                  | Reduce request payload size.                                        |

### 3.3 Domain & Resource Conflicts

| HTTP Status    | Error `code`                                                               | Description / Cause                                            | Recommended Client Action                       |
| :------------- | :------------------------------------------------------------------------- | :------------------------------------------------------------- | :---------------------------------------------- |
| `409 Conflict` | `EMAIL_ALREADY_EXISTS`                                                     | Email address is already registered.                           | Prompt user to login or use a different email.  |
| `409 Conflict` | `USERNAME_ALREADY_EXISTS`                                                  | Username is already taken.                                     | Prompt user to select an alternative username.  |
| `409 Conflict` | `MEDIA_IN_USE`                                                             | Cannot delete media asset because it is embedded in articles.  | Inform user which articles reference the asset. |
| `409 Conflict` | `ARTICLE_CATEGORY_IN_USE`                                                  | Cannot delete article category because active articles use it. | Prompt user to reassign/delete articles first.  |
| `409 Conflict` | `USER_HAS_ASSOCIATED_DATA`                                                 | Cannot delete user who owns articles or uploaded media assets. | Reassign/remove associated content first.       |
| `409 Conflict` | `ROLE_NAME_EXISTS`                                                         | Role name already exists.                                      | Choose a unique role name.                      |
| `409 Conflict` | `PERMISSION_NAME_EXISTS`                                                   | Permission name (`resource.action`) already exists.            | Choose a unique permission identifier.          |
| `409 Conflict` | `SLUG_EXISTS` / `ARTICLE_CATEGORY_SLUG_EXISTS` / `ARTICLE_TAG_SLUG_EXISTS` | Slug is already used by another entity.                        | Append an incremental suffix to the slug.       |

### 3.4 Infrastructure, Storage & Internal Operations

| HTTP Status                 | Error `code`                                                                      | Description / Cause                                                                       | Recommended Client Action                       |
| :-------------------------- | :-------------------------------------------------------------------------------- | :---------------------------------------------------------------------------------------- | :---------------------------------------------- |
| `429 Too Many Requests`     | `RATE_LIMIT_EXCEEDED`                                                             | Request limit reached (10/min auth, 60/min analytics).                                    | Inspect `Retry-After` header and wait.          |
| `500 Internal Server Error` | `INTERNAL_SERVER_ERROR`                                                           | Unhandled server error or recovered panic (details masked).                               | Display generic failure toast; contact support. |
| `500 Internal Server Error` | `LIST_ERROR` / `FETCH_ERROR` / `UPDATE_ERROR` / `DELETE_ERROR` / `REVISION_ERROR` | Database query failure while listing, fetching, updating, deleting, or reading revisions. | Retry request or inspect server logs.           |
| `500 Internal Server Error` | `SEEK_ERROR` / `STREAM_ERROR` / `UPLOAD_FAILED`                                   | Storage stream positioning or backend upload failure.                                     | Retry upload or check storage backend health.   |
| `503 Service Unavailable`   | `SERVICE_UNAVAILABLE`                                                             | Database health probe ping failed or maintenance mode.                                    | Retry with backoff.                             |
| `503 Service Unavailable`   | `MAINTENANCE_MODE`                                                                | Site is in scheduled maintenance (`Retry-After` header included).                         | Display maintenance page with `data.message`.   |
