<!-- ========================================================================= -->
<!-- PRODUCTION HOTFIX PR TEMPLATE — mmdbconnect-go-service                    -->
<!-- Title Convention: hotfix(<scope>): <urgent issue description>             -->
<!-- Example: hotfix(auth): fix token reuse false-positive on parallel refresh -->
<!-- ========================================================================= -->

# Production Hotfix Pull Request

> [!CAUTION]
> Reserved for urgent production bug fixes, security patches, or outage remediations.
> Keep changes strictly minimal: do not include new features, refactoring, or unrelated updates.

---

## 1. Incident Overview & Severity

### Severity Level

- [ ] **P0 — Blocker** (System outage / critical service down)
- [ ] **P1 — Critical** (Data corruption / security vulnerability / core user flow blocked)
- [ ] **P2 — Major** (Severe degradation with limited workaround)

### Incident Metadata

| Attribute                     | Details                                                                      |
| :---------------------------- | :--------------------------------------------------------------------------- |
| **Incident Ticket / Alert**   | <!-- PagerDuty / Sentry / GitHub Issue / Alert URL -->                       |
| **Target Branch**             | `main`                                                                       |
| **Impacted Services / Users** | <!-- e.g., Auth login flow, article publishing worker, all API consumers --> |

---

## 2. Root Cause Analysis (RCA)

### Problem Description

<!-- What exact failure occurred in production? Include relevant error logs, HTTP status codes, or stack traces. -->

### Root Cause

<!-- Why did this happen? What edge case, race condition, or configuration flaw triggered the issue? -->

### Why This Fix Resolves It

<!-- Technical explanation of how the patch safely resolves the root cause. -->

---

## 3. Minimal Scope Verification

- [ ] **Minimal Diff Guarantee** — Contains ONLY the code strictly required to resolve the incident
- [ ] **Zero Refactoring** — No cosmetic refactoring, formatting, or unrelated changes included
- [ ] **Backward Compatibility** — Existing DB schemas, API response envelopes, and client contracts remain intact

---

## 4. Emergency Verification Checklist

- [ ] **Reproduction Test** — A failing test was written reproducing the incident before applying the fix
- [ ] **Regression Test Included** — The new test is committed to permanently prevent regression
- [ ] **Full Test Suite Passed** — `go test -v -count=1 ./...`
- [ ] **Race Detector Passed** — `go test -race ./...`
- [ ] **Docker Build Verified** — `docker build -t mmdbconnect-test:local .`
- [ ] **Staging / Sandbox Verified** — Patch validated against a staging or local production-like environment

---

## 5. Deployment & Rollback Strategy

### Deployment & Monitoring Steps

1. Merge to `main` (triggers `.github/workflows/cd.yml` to build & deploy to `/opt/mmdbconnect`).
2. Verify health probes: `GET /health` and `GET /health/ready`.
3. Monitor structured logs (`docker compose -f /opt/mmdbconnect/compose.yaml logs -f api`) for error rate drop.

### Immediate Rollback Procedure

<!-- If this hotfix causes unexpected side effects, what exact steps restore the previous state? -->

1. Pin the previous stable GHCR image tag in `/opt/mmdbconnect/compose.yaml` and run:
   ```bash
   docker compose pull api && docker compose up -d --no-deps api
   ```
2. Database rollback steps (if any DDL was touched):
   ```bash
   # N/A or specify exact down migration command
   ```

---

## 6. Post-Hotfix Follow-Up & Sign-Offs

- [ ] **Backport to `develop`** — Cherry-pick or merge `main` back into `develop` so the fix is not overwritten by the next release
- [ ] **On-Call / Incident Commander Approval** — `@lead-engineer`
- [ ] **Backend Lead / Architect Sign-Off** — `@architect`
- [ ] **Security Lead Sign-Off** _(required for CVE / auth issues)_ — `@security`
