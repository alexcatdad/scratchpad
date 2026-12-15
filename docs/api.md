# Scratchpad — V1 Data Model and API Contract

**Version:** 0.1  
**Date:** 29 September 2026  
**Status:** Current source HTTP/MCP contract; Go is the default backend

---

## 1. Purpose

This document defines the initial logical data model and HTTP API contract between:

- Scratchpad MCP;
- Scratchpad dashboard;
- Scratchpad server;
- future integrations.

The goal is not to freeze every field permanently.

It establishes stable concepts and API boundaries required to begin implementation.

---

## 2. Identifier Strategy

Scratchpad uses globally unique opaque IDs.

Recommended representation:

```text
UUIDv7
```

or an equivalent sortable globally unique identifier.

Prefixing may be used at serialization boundaries for readability:

```text
proj_...
rec_...
rev_...
rel_...
evi_...
job_...
```

Prefixing is optional implementation detail.

IDs must:

- remain stable across edits;
- survive export/import;
- not encode database engine details;
- not depend on Git path;
- not depend on record ordering.

---

## 3. Project

Conceptual model:

```ts
type Project = {
  id: string;
  name: string;
  slug: string;

  kind: "normal" | "external";

  createdAt: string;
  updatedAt: string;

  settings: ProjectSettings;
};
```

---

## 4. Project Source Identity

A project may have one or more source identities.

```ts
type ProjectSource = {
  id: string;
  projectId: string;

  kind: "git_remote" | "manifest" | "folder" | "manual";

  identity: string;
  displayValue?: string;

  createdAt: string;
};
```

Examples:

```text
kind: git_remote
identity: github.com/alexcatdad/scratchpad
```

```text
kind: manifest
identity: package:scratchpad
```

Project sources can change without changing the project ID.

This supports renamed or moved repositories.

---

## 5. Project Settings

```ts
type ProjectSettings = {
  repoMirroring: {
    enabled: boolean;

    recordTypes: RecordType[];
  };

  crossProjectAnalysis: boolean;

  aiProcessing: boolean;
};
```

Recommended defaults:

### Normal project

```text
repoMirroring: configurable
crossProjectAnalysis: true
aiProcessing: global default
```

### External project

```text
repoMirroring: false
crossProjectAnalysis: false
aiProcessing: conservative/global setting
```

---

## 6. Record Types

```ts
type RecordType =
  | "decision"
  | "adr"
  | "business_decision"
  | "finding"
  | "qa"
  | "failure"
  | "constraint"
  | "project_state";
```

---

## 7. Authority Type

```ts
type AuthorityType =
  "explicit" | "observed" | "inferred" | "derived" | "suggested";
```

Meaning:

### explicit

A person/source explicitly stated or made the decision.

### observed

The recording agent directly observed the outcome.

### inferred

The agent interpreted available evidence.

### derived

Scratchpad generated the information from other records.

### suggested

The system believes this may be useful but does not present it as established knowledge.

---

## 8. Confidence

Confidence is deliberately agent-reported rather than centrally calculated.

Initial representation:

```ts
type Confidence = "high" | "medium" | "low" | "unknown";
```

An optional explanatory field may accompany confidence.

```ts
confidenceReason?: string
```

The vocabulary may evolve later.

---

## 9. Raw Record

```ts
type Record = {
  id: string;

  projectId: string;
  type: RecordType;

  title: string;
  content: string;

  authority: AuthorityType;
  confidence: Confidence;
  confidenceReason?: string;

  happenedAt?: string;
  recordedAt: string;

  actor: RecordActor;
  gitContext?: GitContext;

  createdAt: string;
};
```

The original record is immutable.

Fields such as current display title, tags, and curated metadata should not require rewriting the raw record.

---

## 10. Actor

```ts
type RecordActor = {
  kind: "user" | "agent" | "import" | "system";

  displayName?: string;

  client?: string;
  clientVersion?: string;

  credentialFingerprint?: string;
};
```

Examples:

```json
{
  "kind": "agent",
  "client": "codex",
  "credentialFingerprint": "SHA256:..."
}
```

or:

```json
{
  "kind": "import",
  "displayName": "USB Boop decisions.jsonl"
}
```

---

## 11. Git Context

```ts
type GitContext = {
  repositoryIdentity?: string;

  remote?: string;

  branch?: string;

  commit?: string;

  rootPathHint?: string;

  worktree?: {
    detected: boolean;
    name?: string;
  };

  dirty?: boolean;
};
```

Local filesystem paths should be treated carefully.

They may be useful operationally but should not become permanent cross-machine identifiers.

---

## 12. Type-Specific Data

Each record may have structured payload data.

Conceptually:

```ts
type RecordPayload =
  | DecisionPayload
  | ADRPayload
  | BusinessDecisionPayload
  | FindingPayload
  | QAPayload
  | FailurePayload
  | ConstraintPayload
  | ProjectStatePayload;
```

---

## 13. Decision Payload

```ts
type DecisionPayload = {
  decision: string;
  rationale?: string;

  alternatives?: string[];
  consequences?: string[];
};
```

---

## 14. ADR Payload

```ts
type ADRPayload = {
  context?: string;

  decision: string;
  rationale?: string;

  alternatives?: Array<{
    name: string;
    reasonRejected?: string;
  }>;

  consequences?: string[];
};
```

---

## 15. Business Decision Payload

```ts
type BusinessDecisionPayload = {
  decision: string;
  rationale?: string;

  requestedBy?: string;

  businessContext?: string;

  expectedOutcome?: string;
};
```

No external stakeholder identity system is required.

`requestedBy` is descriptive provenance.

---

## 16. Finding Payload

```ts
type FindingPayload = {
  finding: string;

  environment?: string;

  limitations?: string[];
};
```

---

## 17. Q&A Payload

```ts
type QAPayload = {
  question: string;
  answer?: string;

  limitations?: string[];
};
```

The Go backend accepts an omitted `answer` for unresolved questions; a supplied
answer must be nonempty. Full-pair input remains compatible. Applicable accepted `answers` relationships resolve separately captured
answers without editing the question. See the compact-context contract below.

---

## 18. Failure Payload

```ts
type FailurePayload = {
  expected?: string;
  observed: string;

  cause?: string;
  resolution?: string;

  lesson?: string;
};
```

---

## 19. Constraint Payload

```ts
type ConstraintPayload = {
  constraint: string;

  reason?: string;

  scope?: string;
};
```

---

## 20. Project State Payload

```ts
type ProjectStatePayload = {
  state: string;

  reason?: string;

  previousState?: string;

  followUp?: string;
};
```

V1 should not hard-code a global project-state enum.

Projects may legitimately use:

```text
active
paused
blocked
maintenance
research
archived
```

and other domain-specific states.

---

## 21. Curated Metadata

Mutable metadata is separated from raw content.

```ts
type RecordMetadata = {
  recordId: string;

  displayTitle?: string;

  tags: string[];

  archived?: boolean;

  updatedAt: string;
};
```

Changing metadata creates an audit event.

---

## 22. Record Revision

Raw records are immutable.

A curated amendment or correction creates:

```ts
type RecordRevision = {
  id: string;
  recordId: string;

  revisionNumber: number;

  patch: object;

  reason?: string;

  actor: RecordActor;

  createdAt: string;
};
```

The implementation may store full snapshots rather than patches if simpler.

The required behavior is:

> previous visible states remain reconstructable.

---

## 23. Relationships

```ts
type RelationshipType =
  | "related_to"
  | "supports"
  | "contradicts"
  | "refines"
  | "replaces"
  | "partially_replaces"
  | "depends_on"
  | "implements"
  | "caused_by"
  | "answers";
```

Relationship:

```ts
type RecordRelationship = {
  id: string;

  fromRecordId: string;
  toRecordId: string;

  type: RelationshipType;

  note?: string;

  authority: "explicit" | "inferred" | "suggested";

  createdAt: string;
};
```

AI-created relationships default to:

```text
suggested
```

until accepted.

---

## 24. Evidence

```ts
type Evidence = {
  id: string;
  recordId: string;

  kind:
    | "url"
    | "git_commit"
    | "pull_request"
    | "issue"
    | "file"
    | "conversation"
    | "test"
    | "deployment"
    | "other";

  reference: string;

  revision?: string;

  description?: string;

  createdAt: string;
};
```

A linked source does not automatically mean Scratchpad verified its contents.

---

## 25. Repository Mirror State

```ts
type MirrorState = {
  recordId: string;

  attempted: boolean;
  succeeded: boolean;

  path?: string;

  error?: string;

  updatedAt: string;
};
```

Central-record success and mirror success are independent.

---

## 26. Audit Event

All important mutations produce audit events.

```ts
type AuditEvent = {
  id: string;

  entityType: string;
  entityId: string;

  action: string;

  actor: RecordActor;

  previous?: object;
  next?: object;

  createdAt: string;
};
```

Raw-record creation itself also produces an audit event.

---

## 27. Derived Artifact

```ts
type DerivedArtifact = {
  id: string;

  projectId?: string;

  kind:
    | "summary"
    | "cluster"
    | "pattern"
    | "duplicate_candidate"
    | "relationship_candidate"
    | "recommendation";

  content: object;

  sourceRecordIds: string[];

  generator?: {
    provider?: string;
    model?: string;
    version?: string;
  };

  createdAt: string;
  expiresAt?: string;
};
```

Derived artifacts are rebuildable.

---

## 28. Embedding

Logical representation:

```ts
type Embedding = {
  recordId: string;

  model: string;
  dimensions: number;

  vector: number[];

  createdAt: string;
};
```

Physical representation may differ between SQLite and PostgreSQL.

Embeddings are not part of the export's authoritative knowledge unless explicitly requested.

They may be regenerated.

---

## 29. Owner Profile

```ts
type OwnerProfile = {
  id: string;

  displayName: string;

  github?: {
    username: string;
    avatarUrl?: string;
    profileUrl?: string;
    linked: boolean;
  };

  createdAt: string;
  updatedAt: string;
};
```

There is one owner per installation in V1.

---

## 30. Credentials

Credential records support multiple enrolled credentials.

```ts
type Credential = {
  id: string;

  kind: "ssh" | "webauthn" | "local_key";

  label?: string;

  publicMaterial: object;

  createdAt: string;

  lastUsedAt?: string;

  revokedAt?: string;
};
```

Private credential material is never stored by Scratchpad.

---

## 31. Authentication Challenge

```ts
type AuthChallenge = {
  id: string;

  kind: "ssh" | "webauthn";

  nonce: string;

  expiresAt: string;
  consumedAt?: string;

  createdAt: string;
};
```

Challenges are single-use.

---

## 32. Browser Session

```ts
type Session = {
  id: string;

  credentialId: string;

  expiresAt: string;

  createdAt: string;
  lastSeenAt: string;

  revokedAt?: string;
};
```

---

## 33. Job

```ts
type Job = {
  id: string;

  type: string;

  status: "queued" | "running" | "completed" | "failed";

  payload: object;

  runAfter: string;

  attempts: number;

  startedAt?: string;
  completedAt?: string;

  lastError?: string;

  createdAt: string;
  updatedAt: string;
};
```

---

## 34. HTTP API Conventions

Base:

```text
/api/v1
```

JSON request/response bodies.

Errors use stable machine-readable codes.

Example:

```json
{
  "error": {
    "code": "PROJECT_IDENTITY_REQUIRED",
    "message": "Project identity could not be resolved safely.",
    "details": {}
  }
}
```

---

## 35. Authentication API

### Request MCP challenge

```http
POST /api/v1/auth/mcp/challenge
```

Response:

```json
{
  "challengeId": "...",
  "nonce": "...",
  "namespace": "scratchpad-auth-v2",
  "version": 2,
  "recipient": "https://scratchpad.example.com",
  "purpose": "ssh_login",
  "expiresAt": "..."
}
```

---

### Verify MCP challenge

```http
POST /api/v1/auth/mcp/verify
```

Request:

```json
{
  "challengeId": "...",
  "publicKey": "...",
  "signature": "..."
}
```

Response:

```json
{
  "accessToken": "...",
  "expiresAt": "...",
  "credentialId": "credential_...",
  "captureCapabilities": ["clientSavedAt-v1"]
}
```

`credentialId` identifies the credential that completed this proof. Clients use `captureCapabilities` to confirm that the server preserves the client save timestamp before submitting deferred captures; a missing capability means the client must retain the capture locally. The exact token format may be opaque rather than JWT.

---

## 36. Project Resolution API

```http
POST /api/v1/projects/resolve
```

Request:

```json
{
  "context": {
    "git": {
      "remote": "https://github.com/alexcatdad/scratchpad.git",
      "branch": "main",
      "commit": "abc123"
    }
  }
}
```

Response:

```json
{
  "project": {
    "id": "...",
    "name": "Scratchpad"
  },
  "resolution": {
    "source": "git_remote",
    "confidence": "high"
  }
}
```

Ambiguous:

```json
{
  "error": {
    "code": "PROJECT_IDENTITY_AMBIGUOUS",
    "details": {
      "candidates": []
    }
  }
}
```

---

## 37. Explicit Project Resolution

When the agent has asked the user:

```http
POST /api/v1/projects/resolve-explicit
```

Request:

```json
{
  "name": "USB Boop",
  "context": {
    "folder": "usb-boop"
  }
}
```

The API may:

- match an existing project;
- create a new project;
- request further disambiguation.

---

## 38. Create Record

```http
POST /api/v1/records
```

Request:

```json
{
  "project": {
    "sourceIdentity": "github.com/alexcatdad/scratchpad"
  },

  "record": {
    "type": "finding",
    "title": "USB throughput cannot be obtained from current metadata APIs",
    "content": "...",

    "authority": "observed",
    "confidence": "high",

    "payload": {
      "finding": "..."
    }
  },

  "gitContext": {
    "branch": "main",
    "commit": "abc123"
  }
}
```

Response:

```json
{
  "record": {
    "id": "...",
    "recordedAt": "..."
  },

  "mirror": {
    "eligible": false
  }
}
```

---

## 39. Record Retrieval

```http
GET /api/v1/records/:id
```

Returns:

- raw record;
- current metadata;
- revisions;
- relationships;
- evidence;
- mirror status;
- selected audit information.

---

## 40. Record Search

```http
GET /api/v1/records
```

Possible parameters:

```text
projectId
type
tag
q
from
to
branch
authority
confidence
limit
cursor
```

Example:

```text
GET /api/v1/records?projectId=proj_123&type=decision&q=sqlite
```

Cursor pagination is preferred over offset pagination.

---

## 41. Full-Text Search

Dedicated endpoint may be exposed:

```http
POST /api/v1/search
```

Request:

```json
{
  "query": "why don't we measure transfer speed",
  "projectIds": ["..."],
  "types": ["finding", "qa", "decision"],
  "limit": 20
}
```

Core search remains deterministic.

The Go backend deduplicates each `projectIds` and `types` selector list before
query construction. Their combined distinct count must not exceed 32,700;
larger selections return HTTP 400 `VALIDATION_FAILED`. This applies to both
`POST /search` and the corresponding `GET /records` filters.

Semantic search may augment this later.

---

## 42. Project Context

```http
GET /api/v1/projects/:id/context
```

V1 deterministic result may include:

```json
{
  "project": {},
  "state": [],
  "recentDecisions": [],
  "constraints": [],
  "openFindings": [],
  "failures": []
}
```

AI-generated summaries may augment this later but must remain distinguishable.

---

## 43. Relationships

Create:

```http
POST /api/v1/relationships
```

Accept suggested relationship:

```http
POST /api/v1/relationships/:id/accept
```

Reject suggestion:

```http
POST /api/v1/relationships/:id/reject
```

Human/agent-explicit relationships and AI suggestions should not share indistinguishable authority.

---

## 44. Evidence API

```http
POST /api/v1/records/:id/evidence
```

Evidence references may be added after record creation.

---

## 45. Metadata Update

```http
PATCH /api/v1/records/:id/metadata
```

Example:

```json
{
  "displayTitle": "...",
  "tags": ["ci", "performance"]
}
```

Creates an audit event.

Does not alter raw record data.

---

## 46. Amendments

```http
POST /api/v1/records/:id/revisions
```

Request:

```json
{
  "reason": "Clarified affected scope",
  "changes": {
    "displayTitle": "...",
    "curatedSummary": "..."
  }
}
```

Raw capture remains unchanged.

---

## 47. Project Settings

```http
GET /api/v1/projects/:id/settings
PATCH /api/v1/projects/:id/settings
```

Configurable values include:

```text
repo mirroring
eligible mirror types
cross-project analysis
AI processing
```

---

## 48. Global Settings

```http
GET /api/v1/settings
PATCH /api/v1/settings
```

Potential values:

```text
AI enabled
OpenAI-compatible base URL
model
embedding model
cleanup schedule
default project settings
```

Secrets must not be returned in plaintext after storage.

---

## 49. AI Suggestions

Example:

```http
GET /api/v1/suggestions
```

Types:

```text
duplicate
relationship
pattern
summary
cleanup
```

Accept:

```http
POST /api/v1/suggestions/:id/accept
```

Reject:

```http
POST /api/v1/suggestions/:id/reject
```

Acceptance may create curated relationships/artifacts.

It never rewrites raw source records.

---

## 50. Export

```http
POST /api/v1/export
```

Export must preserve:

- projects;
- project identities;
- records;
- revisions;
- metadata;
- relationships;
- evidence;
- audit history;
- important settings where appropriate.

Generated embeddings need not be exported by default.

---

## 51. Import

```http
POST /api/v1/import
```

Import should support:

### Scratchpad native export

Round-trip capable.

### Legacy decision logs

Initial supported legacy format:

```text
JSONL
```

Import results include diagnostics:

```json
{
  "imported": 800,
  "skipped": 1,
  "warnings": [
    {
      "record": 42,
      "code": "MISSING_ID"
    }
  ]
}
```

Imports must not silently invent historical authority.

---

## 52. Health Endpoints

```http
GET /health
```

Basic process health.

```http
GET /ready
```

Confirms required persistence is available and migrations are valid.

AI provider availability must not determine core Scratchpad readiness.

---

## 53. API Idempotency

Record-creation APIs should support idempotency.

Suggested header:

```text
Idempotency-Key
```

This prevents an agent retry from creating duplicate raw records after network uncertainty.

Idempotency state must be persisted.

For `POST /api/v1/records`, `record.clientSavedAt` is an optional RFC 3339 timestamp supplied by a client that durably accepted the capture before delivery. The server preserves the exact value in the immutable record and in native export/import. It is provenance only: `recordedAt` remains assigned by the server when the central capture commits, and `happenedAt` continues to describe when the recorded event occurred. Omitting `clientSavedAt` preserves compatibility with older callers and records. It participates in the persisted idempotency identity, so replaying the same request preserves the original record while changing this timestamp with the same key returns `CONFLICT`.

---

## 54. Concurrency

Mutable operations should use optimistic concurrency where needed.

Possible mechanism:

```text
version
```

or:

```text
ETag / If-Match
```

Raw record creation is append-only.

Conflicting curated edits must not silently overwrite one another.

---

## 55. Error Codes

Initial stable error set:

```text
AUTH_REQUIRED
AUTH_INVALID
AUTH_CHALLENGE_EXPIRED
AUTH_CHALLENGE_USED

PROJECT_NOT_FOUND
PROJECT_IDENTITY_REQUIRED
PROJECT_IDENTITY_AMBIGUOUS

RECORD_NOT_FOUND
INVALID_RECORD_TYPE
INVALID_RELATIONSHIP
RELATIONSHIP_CYCLE

MIRROR_NOT_ALLOWED
MIRROR_FAILED

VALIDATION_FAILED
CONFLICT

AI_DISABLED
AI_UNAVAILABLE

IMPORT_INVALID
EXPORT_FAILED
```

Additional codes may be added without changing the overall response envelope.

---

## 56. MCP-to-API Flow

Typical write:

```text
Agent calls record_finding
        ↓
MCP snapshots repo and per-call mirror consent
        ↓
MCP submits immutable capture to local service
        ↓
service stores encrypted receipt, then authenticates and delivers centrally
        ↓
central record persisted
        ↓
if saved consent and project settings permit:
service delivery adapter mirrors to repo
        ↓
MCP returns durable receipt and separate mirror outcome
```

---

## 57. First Implementation Milestone

Implement only the minimum necessary for:

```text
project resolution
+
MCP authentication
+
record creation
+
record retrieval
+
SQLite persistence
+
dashboard listing
```

Initial API subset:

```text
POST /auth/mcp/challenge
POST /auth/mcp/verify

POST /projects/resolve

POST /records
GET  /records
GET  /records/:id

GET /projects
GET /projects/:id
```

Everything else can build on this stable core.

---

## 58. Compatibility Rule

The HTTP API is the contract between the local Go MCP, generated clients and the
central application, including the Go backend.

Neither implementation may rely on internal types from the other language/runtime.

The implemented [OpenAPI 3.1 contract](openapi.json) drives deterministic
TypeScript and Go clients. Preserve their wire behavior during backend replacement;
new compact context is explicitly versioned and does not silently replace legacy
context. See §67 and [the client runbook](runbooks/api-clients.md) for consumption
and verification. Generated interfaces do not replace server-side runtime
validation, authorization or consent checks.

## 59. Accepted clarification — enrollment contract requirements

The owner accepted browser-first setup and administrator-controlled recovery on 2026-09-29; see [the historical architecture §24](archive/p0-baseline/architecture.md#24-accepted-clarification--owner-enrollment-and-recovery) and decision `scratchpad-20260929-010`.

The authentication contract must additionally support initial setup-token redemption with first-passkey registration, authenticated credential enrollment with MCP proof of possession, and a separate audited replacement-passkey recovery flow. Setup/recovery capabilities are short-lived and single-use; initial setup stays disabled after owner enrollment. These flows must preserve project data and restart-safe authentication semantics. Their endpoint names and exact wire formats will be specified during implementation.

## 60. Accepted clarification — MCP session lifetime

Per decision `scratchpad-20260929-011`, successful MCP challenge verification issues a session token valid for up to 24 hours, unless revoked earlier. The client stores it only in MCP process memory and authenticates again after restart or expiry. Credential revocation immediately invalidates associated sessions. No refresh-token API is required initially. Server-side authorization state must survive application restarts; challenges remain random, short-lived, and single-use. Exact signing and token representation remain implementation details.

## 61. Accepted clarification — local workspace selection

Project-scoped MCP tools accept optional `workingDirectory`; otherwise discovery starts from the process launch directory (decision `scratchpad-20260929-012`). Resolve context separately for each call and return the resolved project so the caller can see which project was used.

`workingDirectory` selects local MCP filesystem context, not a filesystem location for the central API to access or a permanent project identity. The MCP sends resolved project/Git context through the API; existing non-Git and ambiguity rules still apply.

## 62. Accepted clarification — capture payload and evolution

Decision `scratchpad-20260929-013` clarifies §§9, 12–20, and 38:

- Include typed `payload` explicitly in persisted and retrieved records. MCP callers provide natural type-specific fields once; readable `content` is generated deterministically from them and is not a second mandatory caller-authored body.
- Use the already resolved `projectId` on creation for Git and non-Git projects. The original source-identity example is illustrative discovery context, not the only supported creation path.
- The server assigns record IDs, receipt timestamps, and authenticated credential attribution. Caller-supplied source/actor descriptions do not override verified credential identity.
- Keep initial required fields small and evolve payload shapes through usage. Optional additions and improved renderers must not require rewriting immutable historical captures. Maintain historical readability and distinguish original payload from generated display/search representations.
- This clarification does not authorize dropping original imported content or unrecognized legacy fields. Legacy source preservation remains required.

The user's approval explicitly requires flexibility. Versioning and client-compatibility mechanics will be specified during implementation; a configurable schema engine is not an initial requirement.

## 63. Accepted clarification — retry and edit-conflict semantics

Decision `scratchpad-20260929-014` fixes the behavior described in §§53–54:

- Same capture request identity with the same content returns the existing record.
- Reuse of that identity with changed content returns `CONFLICT`.
- Different intentional captures remain separate even if their text matches.
- A mutable edit based on an outdated revision returns `CONFLICT` rather than overwriting a concurrent change.
- No automatic merge or content-based deduplication is required.

Persisted idempotency state and an explicit revision precondition must support these behaviors. Concrete key scope, equality rules, retention, and version-versus-ETag syntax will be specified during implementation.

## 64. Accepted clarification — mirror outcome contract

Per decision `scratchpad-20260929-015`, repository mirroring requires per-capture local MCP consent and project permission, with `decision`, `adr`, and `business_decision` eligible by default. The MCP snapshots the working directory, Git context and mirror consent into the durable service request. The service delivery adapter persists centrally before any mirror append and performs the repository write against that saved checkout scope. Return the central record identity even if mirroring fails, with an explicit partial-success outcome. Retrying must not duplicate central or local records.

The MCP reports the service's mirror outcome for the original capture/checkout. This is not browser-to-repository synchronization, and no automatic Git commit or push is authorized by mirroring.

## 65. MVP implementation extensions

These additions document the current wire behavior while preserving the accepted flexible capture model.

- `ProjectSettings.enabledRecordTypes` is an array of initial record type names. Older stored settings default to all types. Disabling a type prevents new captures; it does not discard imported history.
- `PATCH /projects/:id` accepts `name`, `kind`, and optimistic version information (`If-Match` or `expectedVersion`). Switching to external disables mirroring and cross-project analysis; the owner can explicitly reenable either afterward.
- Legacy imported records may have `authority: null` when the source does not establish authority. New captures still require an explicit authority vocabulary value. The importer preserves original source claims without treating them as verified identity or current policy.
- JSONL import accepts `{format: "jsonl", projectId, jsonl, source: {filename}}` or `sourceName`. Results include `imported`, `skipped`, per-line `warnings`, and `records` entries containing `line`, `recordId` where available, and `status`. Safe historical IDs survive; fallback IDs retain their original value in provenance.
- Native import accepts up to 64 MiB request bodies; JSONL text is capped at 32 Mi UTF-16 code units within that body limit. Other request bodies remain limited to 8 MiB. Imports are transactional and reject malformed native relationships, missing metadata, and conflicting identities.
- Project context retains its original arrays and adds `currentState`, `stateHistory`, `applicableRecords`, `partiallySuperseded`, `historicalRecords`, and `requiresReview`. Contextual records include `applicability`, `replacedBy`, and historical-status annotations. Imported claims remain visibly unverified.
- Record detail includes audit events for associated relationships and evidence as well as record mutations. Metadata revisions retain before/after snapshots.
- `GET /ready` returns `503 DATABASE_NOT_READY` if supported schema markers or required persistence objects are unavailable or unsupported. Startup validates existing databases before applying configuration or DDL; unsupported or incomplete existing schemas are refused rather than silently repaired.
- Date bounds and context ordering compare timestamp instants, preserving user-supplied fractional-second precision. Bounds are inclusive; equivalent representations denote the same instant.

Native export is a portable knowledge archive, excluding authentication state. Exported AI configuration audits omit previous and next snapshots; global-policy audit snapshots include only recognized policy fields. Stored audit history remains unchanged. The administrator's `backup <absolute-destination>` command creates a consistent full SQLite snapshot, including credential/session/retry state. Operational restore requires a stopped service and a fresh destination volume; see the server and deployment runbooks.

## 66. Remaining-product implementation extensions

These extensions describe the source implementation after the SQLite MVP. They do not retroactively add capabilities to the published v0.1.3 artifacts. Verify the installed version and release evidence before using the newer interfaces.

### Persistence and owner presentation

`SCRATCHPAD_DATABASE_URL` selects PostgreSQL when set to a `postgres://` or `postgresql://` URL; otherwise `SCRATCHPAD_DATABASE_PATH` selects SQLite. Both engines implement the same API, persisted authentication, idempotency, optimistic concurrency, audit, and deterministic search semantics. PostgreSQL uses native full-text search. Startup initializes an empty application database and refuses unsupported or incomplete existing schemas. Use a dedicated PostgreSQL database.

`GET /profile` returns `{profile, database: {engine: "sqlite" | "postgresql"}}`. The read-only engine indicator never exposes the connection URL. `PATCH /profile` accepts `{displayName, expectedVersion}` and returns `{profile}`. Display names are presentation data, not authentication.

### Optional AI configuration

`GET /ai/settings` returns the configuration directly, not under a `settings` wrapper. `PATCH /ai/settings` accepts an explicit `expectedVersion` (or `If-Match`) and any configurable fields:

```ts
type AiSettings = {
  enabled: boolean;
  baseUrl: string;
  embeddingBaseUrl: string;
  model: string;
  embeddingModel: string;
  embeddingDimensions: number;
  scheduleMinutes: number;
  requestTimeoutSeconds: number;
  maxOutputTokens: number;
  reasoningEffort: "default" | "none" | "low" | "medium" | "high" | "xhigh";
  similarityThreshold: number;
  analysisModes: string[];
  apiKeyConfigured: boolean;
  version: number;
};
```

`apiKey` is a write-only optional field: omitting it preserves a stored key; an empty string removes it. `embeddingBaseUrl` optionally sends embedding requests to a separate endpoint; an empty string (the default) uses `baseUrl`. The API key is sent only to `baseUrl`, never to a separate embedding endpoint. Responses and audit configuration snapshots expose only whether a key is configured. Provider URLs must be HTTP(S), without embedded credentials, a query, or a fragment. `enabled` defaults to false. A schedule of `0` means manual processing only. The API accepts similarity thresholds from `-1` to `1`; the dashboard presents the usual nonnegative range. Provider request timeouts are configurable from 5 to 3,600 seconds, default 600. Reasoning effort defaults to `none`; `default` omits the provider-specific override. Choose a supported effort for the configured model. `maxOutputTokens` limits generated output (256–32,768; default 4,096). Size the timeout to the model and hardware: a large local model may require more than 180 seconds.

Go `analysisModes` accepts `summary`, `classification`, `duplicate_candidate`, `relationship_candidate`, `contradiction`, `cluster`, `pattern`, and `recommendation`; an empty array disables analysis modes. Supplied `export` modes return HTTP 400 because documents require an explicit document job. Historical stored `export` entries are ignored in effective analysis settings without rewriting configuration at startup; ordinary memory, embedding and explicit document jobs remain available.

The Go backend encrypts persisted reusable provider tokens and adds safe
`secretProtection.status` metadata: `protected`, `pending_conversion`,
`unavailable`, or `not_required`. Secret-dependent calls with a missing/wrong key
or invalid ciphertext return `SECRET_UNAVAILABLE` without provider dispatch or
plaintext fallback. A separately supplied retained key file permits unattended
restarts and legacy conversion, independently of ordinary schema upgrades.
Ordinary memory and providers requiring no token remain available. Responses,
audits and knowledge exports never include the token or ciphertext. See the
[secret configuration and recovery contract](runbooks/go-secret-configuration.md).

`GET /settings` and optimistic `PATCH /settings` additionally control `defaultProjectSettings` for new normal/internal projects. Existing projects retain their settings; external projects use conservative defaults regardless of normal-project defaults.

`POST /ai/test` uses synthetic completion and embedding input and returns `{ok, model, embeddingModel, dimensions}`. It does not process project history. The completion provider uses OpenAI-compatible chat completions; embedding requests use the compatible embeddings endpoint. Model output is schema-validated and cannot supply arbitrary source IDs.

### Jobs, scope and semantic retrieval

`GET /ai/jobs` returns `{jobs}`. On the Go backend, listing defaults to 100 retained jobs and accepts `limit` from 1 to 200. Follow the optional `nextCursor` with `cursor` for older history; a final page omits `nextCursor`. Ordering retains creation time descending, followed by stored creation time and ID ascending for ties. The additive `hasActive` flag reports live running attempts or eligible work independently of the selected page. Queued work counts while AI is enabled, including future-due legacy jobs and passage jobs matching the current fingerprint and processing version when PostgreSQL RAG is available. Disabled admission and incompatible or unavailable queued passage generations do not keep polling active. Running attempts with valid unexpired UTC leases remain active while settling, including after admission is disabled or the generation changes. Expired running attempts count only when currently eligible for worker recovery; missing or malformed leases do not count. Listing does not contact providers or decrypt tokens; transient provider/key availability is not an activity guarantee. Dormant job status and provenance remain unchanged, and compatible settings can resume retained work. The page and active flag share one read snapshot. Poll one returned portable entity identity with `jobId`, which returns at most one job (an empty array when absent). `jobId` cannot be combined with `cursor`. Invalid limits, empty query values, malformed cursors and invalid portable job IDs return HTTP 400. Pagination preserves database history. The dashboard replaces bounded pages and uses `hasActive` to continue polling even when active jobs are outside the page; it retains the original response fallback on the TypeScript runtime. MCP `get_ai_jobs` accepts these optional query fields and preserves continuation metadata.

`POST /ai/jobs` accepts `{type: "analyze" | "embed" | "export", projectId?, projectIds?, crossProject?, format?}` and returns HTTP 202 `{job}`. Choose one project for ordinary operations or explicitly request `crossProject: true`. Every selected project must permit the operation; explicitly selecting a denied project returns `AI_NOT_ALLOWED`. Unspecified cross-project scope includes only participating projects.

Go analysis completes with `artifactIds: []` and persisted `AI_INSUFFICIENT_EVIDENCE` warnings when all structurally valid selected suggestions are intentionally filtered for insufficient support; malformed provider output and empty requested documents remain errors.

`POST /ai/jobs/:id/retry` accepts `{expectedVersion}` and returns HTTP 202 `{job}` for a failed job. Jobs retain status, attempts, due time, last error and lease state in the database. The worker recovers expired leases and bounds automatic attempts; retry is a separate audited action. A failed passage-indexing job can be explicitly retried only when PostgreSQL RAG is available and its retained fingerprint and processing version match current settings. Otherwise the request returns HTTP 409 without changing its failed status, version or source provenance; restore compatible settings before retrying. Scheduling and worker execution remain independent of core readiness.

`POST /search/semantic` accepts `{query, projectId?, projectIds?, crossProject?, limit?}` and returns `{results: [{record, score}], model}`. An absent compatible index returns an empty result with `indexRequired: true`. Embeddings are compared only when provider/model/dimension fingerprint and source-content identity match. Changing the embedding configuration requires rebuilding the compatible index. Consent is evaluated before provider calls and before returning results; deterministic `/search` and `/records` remain independent of embeddings.

New ordinary embeddings mark exact persisted-source hashes with `sourceHashVersion: "exact-json-v1"`. Historical unmarked embeddings retain compatibility with their previous float64 source hash, while semantic responses and current-source fences preserve exact immutable JSON numbers. Provider input remains title plus rendered content; this hash transition does not require rebuilding vectors.

When compatible embeddings exist, the Go backend adds `indexCoverage` to
`POST /search/semantic` responses. `complete` means all eligible sources have
compatible embeddings. With `incomplete`, the result may omit matches. An
`indexRequired: true` response omits coverage. Older servers can omit coverage
on any response.

### Suggestions and documents

`GET /suggestions` returns `{suggestions}` and accepts `projectId`, repeated `projectIds`, and `crossProject=true` filters. On the Go backend, `limit` defaults to 100 readable artifacts and accepts 1–200. Follow the optional opaque `nextCursor` with `cursor` in the same scope; `hasMore` is true only when another currently readable artifact exists. Invalid limits, empty or malformed cursors, and scope changes with a cursor return HTTP 400. Ordering compares creation timestamp instants descending and the existing stored-time/ID tie order. Privacy filtering precedes page completion; hidden artifacts do not produce continuation or count hints. Bulk validation uses a consistent read-only snapshot, with current authorization, global AI enablement and selected dependency-project consent rechecked before response. MCP `get_suggestions` forwards optional `limit` and `cursor`, preserving continuation metadata; explicit pagination against a legacy response fails clearly. Insights replaces bounded pages with Latest/Older controls and resets continuation when its scope changes. Artifact kinds are `summary`, `classification`, `duplicate_candidate`, `relationship_candidate`, `contradiction`, `cluster`, `pattern`, `recommendation`, and `export`. Artifacts retain source IDs, participating project IDs, generator metadata, creation/generation timestamps, derived authority, and review status `pending`, `accepted`, or `rejected`.

`POST /suggestions/:id/accept` and `/reject` require `{expectedVersion}` and return `{suggestion}`. Acceptance creates an audited curated artifact. Classification can update audited curated tags/summary; an explicitly scoped relationship candidate can create a relationship while preserving AI derivation. No review action changes original captures, deletes source records, silently supersedes decisions, or turns AI interpretation into an explicit human decision. Current consent gates access to older artifacts as well as new analysis.

`POST /summaries/export` accepts `{projectId, format}` and returns HTTP 202 `{job}`. Formats are `handoff`, `architecture`, `decisions`, `client_history`, and `adr`. The generated `export` artifact contains private Markdown and server-added source citations. A requested document with no source records fails terminally on its first attempt with a clear no-sources message, without contacting the provider or inventing an artifact. Single-project completion inputs use ascending timestamp instants across batches with stable equivalent-time ties. Cross-project completions retain round-robin batch membership for fair independent-project coverage, then present each selected batch chronologically with stable ties; separate cross-project batches do not promise global chronological order. The complete generated document is limited to 50000 UTF-16 units, including combined sections, the draft label and source citations. Oversized documents fail terminally with a clear limit message before any artifact is activated; generation stops once accumulated sections exceed the limit. Downloading/sharing a document is a separate owner action; generation does not publish it or grant access to the instance.

Native knowledge exports now also preserve owner presentation profiles, AI artifacts and curated artifacts with their source references. They exclude credentials, sessions, challenges, setup tokens, retry identities, provider secrets/configuration, scheduled jobs and embeddings. Full operational PostgreSQL backup uses `pg_dump`/`pg_restore`; the administrator `backup` command remains SQLite-only and returns `BACKUP_EXTERNAL` for PostgreSQL.

### MCP extensions

The local stdio server adds `semantic_search`, `get_suggestions`, `process_memory`, `get_ai_jobs`, and `generate_document`. Project-scoped AI tools use explicit `projectId` or the existing checkout/working-directory discovery. Cross-project operations require `crossProject: true`; optional `projectIds` constrain that explicit scope. `process_memory.type` is `analyze` or `embed`; `generate_document.format` uses the five formats above. Poll `get_ai_jobs`, then read source-linked artifacts with `get_suggestions`. These tools neither enable AI nor override owner project consent. Existing `search_memory` remains deterministic. `semantic_search.limit` is optional and accepts integer values from 1 to 100; supplied null, nonpositive, fractional, nonnumeric or larger values fail before backend dispatch. Omission retains the backend default.

The machine-readable [OpenAPI 3.1 contract](openapi.json) documents the implemented routes and schemas. It can be consumed without generated clients; authentication and optional project-consent boundaries remain server-enforced.

Private AI Markdown exports include an application-generated draft label and validated source links. The label is added after model validation, independently of provider wording, so downloaded files retain their derived authority outside the dashboard.

Document source links use the instance's configured public origin and open the authenticated dashboard record detail. They remain usable from a downloaded file; possessing the document does not bypass instance authentication.

## 67. Optional extension interfaces

`POST /profile/github` accepts `{username, expectedVersion}` to link or refresh a public GitHub user profile. `DELETE /profile/github` accepts `{expectedVersion}` to unlink it. Both require the existing authenticated owner and return `{profile}`. Profile versions start at zero before the first stored presentation profile. The optional `profile.github` snapshot contains `username`, nullable public `displayName` and `avatarUrl`, `profileUrl` and `fetchedAt`. Public linkage does not alter credentials or authenticate the owner.

Semantic search ranks stored embeddings in the server process on SQLite and PostgreSQL and does not use pgvector. pgvector is required only by optional passage RAG (`SCRATCHPAD_RAG_ENABLED=true`, PostgreSQL, an operator-installed extension in the application schema); see the [RAG runbook](runbooks/go-rag.md). Neither changes capture authority or the HTTP boundary.

The OpenAPI contract drives deterministic TypeScript and Go client generation. Follow the API client runbook for generation, compilation, package consumption and actual authenticated integration checks. Generated clients preserve the central API's authentication, optimistic concurrency, typed errors and explicit project scope.

## Accepted clarification: durable client capture timestamps

Successful MCP proof verification returns the authenticated `credentialId` and
`captureCapabilities`. The currently supported capture capability is
`clientSavedAt-v1`; clients use it to determine whether an optional
`clientSavedAt` timestamp can be sent with a capture. The timestamp is the
client-observed time the capture was durably accepted locally. It must be an
RFC 3339 date-time with an offset, is preserved on the immutable record and in
native export/import, and participates in durable retry identity. A replay with
the same request identity but a different timestamp conflicts. Older callers
may omit it; the server never invents it. Server-owned `recordedAt` continues
to identify central acceptance. This field is stored within the existing record
entity and requires no schema migration.

## 68. GitHub owner-access authorization

The accepted [GitHub owner-access ADR](adr/0001-github-owner-access.md) expands authentication beyond the historical presentation-only profile interface in §67. Public `/profile/github` snapshots remain descriptive; verified owner binding is separate and cannot be created by submitting a username.

The existing `POST /auth/mcp/challenge` and `/auth/mcp/verify` wire contract accepts either an independent locally enrolled SSH credential or an eligible synchronized GitHub-managed public key. Challenge signatures use the version 2 recipient-bound OpenSSH SSHSIG transcript described below; private material stays local. Proof of possession is mandatory. Machine sessions last up to 24 hours, with eligibility rechecked on every request and renewal: persistent local blocks, successful-sync removals, account unlink/replacement and cache expiry invalidate GitHub-derived access immediately.

GitHub synchronization collects both SSH authentication and SSH signing keys completely before applying changes. Its persisted last successful refresh defines the 24-hour authorization deadline; a failed or incomplete refresh and a server restart do not extend it. Independent local credentials are exempt from GitHub cache freshness. GPG keys are unsupported.

GitHub browser sign-in authenticates only the bound stable GitHub user ID. Initial binding requires the single-use administrator setup token; an initialized instance requires authenticated linking. Account replacement requires fresh existing authentication; unlinking requires fresh independent authentication. Administrator recovery supplies the independent recovery path. Preserve projects and local credentials, invalidate GitHub-derived access and audit these transitions without exposing secrets. The implemented OpenAPI contract specifies concrete OAuth and administration request/response interfaces.

### OAuth and management routes

All paths below are relative to `/api/v1`. `GET /auth/status` includes `githubConfigured`. OAuth starts with `POST /auth/github/options`, passing `intent` as `setup`, `login`, `link`, `replace` or `recover` and the setup/recovery capability where required. It returns `{authorizationUrl}` and requires the expected Origin. `GET /auth/github/callback` consumes the browser-bound single-use state and authorization code, establishes the server session and redirects to the dashboard. Tokens and secrets are never returned to the client API.

Authenticated browser `GET /auth/github` reports `configured`, nullable `binding: {accountId, username}`, nullable `lastSuccessfulSyncAt` and `cacheExpiresAt`, `cacheValid`, nullable `lastSyncError`, `keys: [{publicKey, fingerprint, categories, blocked}]` and `freshAuthenticationRequired`. `POST /auth/github/sync` performs a complete refresh and returns that status. `POST /auth/github/block` accepts `{publicKey, blocked}` and returns the updated status. Public key material is not a secret.

`DELETE /auth/github` requires a fresh independent local browser authentication and returns `{unlinked: true}`. Replace requires fresh existing browser authentication. Freshness is at most five minutes from actual proof, not a renewed session timestamp. Recovery uses the administrator's distinct recovery capability. Configure the optional paired `SCRATCHPAD_GITHUB_CLIENT_ID` and `SCRATCHPAD_GITHUB_CLIENT_SECRET`; callback origin comes from `SCRATCHPAD_PUBLIC_URL` with `/api/v1/auth/github/callback`.

## Accepted clarification: recipient-bound SSH proof (2026-10-09)

Both SSH challenge endpoints return version `2`, namespace `scratchpad-auth-v2`, recipient (the configured server origin), purpose (`ssh_login` for MCP login or `ssh_enroll` for browser enrollment), challengeId, nonce and expiresAt. Sign the UTF-8 encoding of this compact JSON array, without a trailing newline:

`["scratchpad-ssh-proof",2,recipient,purpose,challengeId,nonce,publicKey,expiresAt]`

Use JSON string escaping and no whitespace between elements. Normalize publicKey to its first two whitespace-separated OpenSSH fields, joined by one space; omit the comment. Preserve the exact returned expiry string. The signer derives recipient from its locally configured Scratchpad URL origin (or the dashboard's local browser origin), requires the returned recipient to match, and requires the expected purpose, version, namespace and unexpired challenge before signing. The challenger cannot select the signer's trusted recipient. The server independently reconstructs the transcript from stored challenge context and its configured origin. Challenges retain their two-minute expiry and single-use consumption; credential eligibility and revocation remain authoritative.

Upgrade the server, MCP binary and manual/SDK signing integrations together. Version 1 nonce-only signatures and pending version 1 challenges are rejected; request a fresh version 2 challenge. There is no legacy fallback. Existing issued sessions retain their existing expiry and revocation policy; their next renewal requires version 2.

## Accepted clarification: AI dispatch configuration snapshots (2026-10-09)

Each provider request uses endpoint, models, API key and dispatch generation from one stored AI settings snapshot. Configuration updates, including key-only replacement or removal, increment a persisted dispatch generation under the existing optimistic version check. The generation lives in the existing entity JSON for both SQLite and PostgreSQL; legacy settings start at generation zero without a destructive migration. Credentials and generation do not enter public settings or audits.

Before each outbound request, admission checks the generation against current settings in the same short store transaction used to serialize configuration updates. The transaction ends after initiating the request, without waiting for the provider response. A request already admitted/transmitted cannot be recalled. A changed configuration stops future batches, discards job outputs and exposes a failed job with a safe configuration-change message. The owner may retry using current settings. Connectivity tests and semantic search use the same boundary; global/project consent checks remain required. Key-only changes do not alter the embedding compatibility fingerprint or invalidate compatible stored embeddings.

## Accepted clarification: opaque entity route identifiers (2026-10-09)

Native imports accept stable entity IDs of 1–500 ASCII letters, digits, underscore, dot, colon, tilde or hyphen, excluding the complete dot segments `.` and `..`. IDs cannot contain URL delimiters, percent escapes, backslashes, whitespace or control characters. The same constraint applies to imported entity references; source repository identity strings retain their separate format. Invalid native IDs reject the entire transaction. Legacy JSONL continues preserving supported historical IDs or mapping unsuitable source IDs to deterministic opaque record IDs while retaining original provenance.

Dashboard entity URLs encode IDs, and its request boundary rejects malformed stored route IDs before sending a request. Server entity routes decode one segment exactly once and validate it before lookup. Safe colon-containing record IDs therefore retain record detail and mutation reachability, native import/export round trips and optimistic versions. Existing malformed native IDs can still be exported for recovery; dashboard action and detail requests for them fail safely instead of selecting another entity or endpoint.

For compatibility, `credential` audit references for exactly `github.key_blocked` and `github.key_unblocked` also accept historical SHA-256 fingerprints (`SHA256:` followed by 43 standard Base64 characters). These generated references are audit metadata, never routable entity identifiers. This exception preserves unmodified native exports from GitHub key blocking; other audit references retain the opaque-ID constraint.

## Accepted clarification: authenticated SDK transport (2026-10-09)

The TypeScript and Go authenticated client factories reject remote plaintext HTTP before creating a credential-bearing request. Supported development HTTP hosts are exactly localhost (case-insensitive), 127.0.0.1 and IPv6 ::1; misleading suffixes and mapped IPv6 forms are not accepted as substitutes. HTTPS remains supported. Both factories require an instance origin without user information, a path prefix, query or fragment; API paths already include /api/v1. Errors use fixed safe descriptions, never supplied bearer tokens or embedded credentials.

Default transports do not follow redirects. TypeScript uses Request redirect:error, and Go configures its default or a cloned supplied *http.Client to return the redirect response without following it. Custom fetch/HttpRequestDoer implementations must honor the same credential-forwarding boundary. Authentication enrollment and renewal remain explicit caller/server responsibilities.

Authenticated SDK origins require literal canonical IPv4 loopback spelling `127.0.0.1`; shorthand, integer, hexadecimal, escaped and trailing-dot spellings are rejected before WHATWG normalization can change their meaning. IPv6 loopback textual forms still canonicalize to `::1`. Explicit ports must be numeric and in 1–65535; empty ports are rejected.

Go server `SCRATCHPAD_PUBLIC_URL` configuration rejects noncanonical numeric IPv4 hostnames, including empty hexadecimal `0x` components, with `CONFIG_INVALID`; use canonical dotted-decimal IPv4.

The TypeScript authenticated client binds per-request URLs to its configured instance origin before fetch. Typed baseUrl overrides cannot redirect owner headers to a different HTTP or HTTPS origin; same-origin overrides remain valid. Its request boundary also fixes redirect:error even when per-request options request following redirects. Caller-installed middleware and arbitrary custom transports remain trusted extensions responsible for preserving this boundary. Bare query/fragment delimiters are invalid origins in both SDKs.

The Go authenticated factory also guards the final Do boundary after generated per-call request editors. The effective request origin and HTTP Host override must match the configured scheme, normalized hostname and effective port before the underlying transport is called. Request editors cannot forward factory bearer headers to another origin. TypeScript rejects literal user-information delimiters even when parsed username/password are empty.

### Accepted clarification: source-bound derived artifact review (2026-10-09)

Generation, native import and suggestion acceptance enforce per-kind content and source-reference invariants. AI relationship candidates and contradictions require distinct cited endpoints and cannot create `replaces` or `partially_replaces` edges. Acceptance independently revalidates stored content and current project consent before any writes. Classification binds one source and validates string tags and classification; export artifacts require Markdown. Invalid preexisting derived content remains immutable historical evidence, is hidden from suggestions and cannot be accepted. Invalid imported content rejects the transaction without modifying original captures. Valid ordinary relationships and curated artifacts remain portable, including restoration while AI is disabled; review requires renewed current consent.

Native curated artifacts must match the kind, content, citations, participating projects and generator of their referenced accepted suggestion. Import rejects mismatches atomically, including otherwise identical existing rows. Source validation during review loads records and projects in batches so large historical exports do not issue one database query per citation.

### Accepted clarification: complete AI privacy inputs (2026-10-09)

AI artifacts carry server-owned `privacyDependencies` with `{version: 1, recordIds, projectIds, crossProject}` for every record and project metadata input supplied to the completion. Display citations are separate and cannot reduce this dependency set. Persistence, retrieval and review enforce all dependencies and current consent; project-scoped views cannot expose output influenced by outside projects. Curated derivatives retain dependencies. Cross-project acceptance creates a gated curated interpretation without copying it into project-local metadata or relationships; single-project review behavior remains available. Native archives preserve and validate known dependencies. Legacy artifacts with unknown input provenance remain immutable historical evidence, fail closed for suggestion access/review and require regeneration.

Curated native privacy dependencies must exactly match their referenced accepted suggestion. Missing dependency provenance is preserved as historical evidence and cannot become readable or reviewable AI output through import. Privacy references share the source snapshots used for derived validation; dependency identifiers obey the opaque-ID contract.

Single-project classification and relationship acceptance effects remain available when the dashboard requests cross-project mode but only one actual dependency project participates. Cross-project consent is still required for that requested mode. Typed API artifacts expose optional versioned privacyDependencies; absence represents unknown historical provenance.

## Accepted clarification: bounded optional mirroring

Issue #22 retains central-first immutable capture and stable retry identities. Optional repository mirroring rejects nonregular targets before and after a nonblocking, no-follow root-scoped open. Its existing five-second context also bounds scan reads and processing; cancellation releases owned locks and returns explicit mirror failure with the saved central record identity. See [the mirror runbook](runbooks/security-22-bounded-mirroring.md) for recovery and filesystem limits.

## Go replacement addition: unresolved questions and compact context

The Go backend accepts question-only `qa` payloads with nonempty `question` and an omitted `answer`. Supplied answers remain nonempty strings. Capture answers separately and connect accepted `answers` relationships from answer to question; selected-project context resolves questions only from applicable, fully current, nonempty evidence. Suggested, archived, superseded, partial, unverified and out-of-scope sources do not resolve them. Original captures remain immutable. Full-pair QA remains supported; historical TypeScript artifacts required an answer and remain relevant only to pre-upgrade compatibility tests.

The existing context response remains the default or explicit `version=1`. Explicit `version=2` returns distinct source previews, section references, lifecycle/authority/confidence, counts and truncation under response limits. The separate `/projects/{id}/context/compact` endpoint defaults to version 2 and supports generated SDKs without changing the legacy Go method signature. Limits are `limit` (1–100, default 20), `maxChars` (4096–64000 serialized UTF-8 bytes including newline, default 12000), and `previewChars` (32–2000 UTF-16 units, default 320). Current state is selected before history limits. Source detail remains available by ID. See [the contract and runbook](runbooks/go-context.md) for fields, omission reporting, compatibility and verification limits.

## Go replacement addition: RAG availability

Authenticated `GET /rag/status` reports the separate new RAG prerequisite state:
`enabled`, `available`, `database` (`sqlite` or `postgres`), and `reason`
(`disabled`, `postgres_required`, `pgvector_required`, or `available`).
`pgvectorVersion` is included only when available. The deployment opt-in is
`SCRATCHPAD_RAG_ENABLED=true`; false or unset disables it. The live application
schema must contain pgvector. The server does not install extensions, and missing
RAG prerequisites do not disable ordinary memory or existing semantic search.
This Go addition is separate from the semantic passage routes
below and does not itself report indexing coverage. See [the RAG runbook](runbooks/go-rag.md) for verification and
the remaining implementation boundaries.

## Go replacement addition: passage indexing and semantic evidence

Authenticated `POST /rag/index` accepts project scope and `recordId`, and returns
`202 {job}`. A repeated request reuses the source generation. `rebuild: true`
requires the current `expectedVersion` and a completed or failed job; active jobs
return a conflict. Indexing is asynchronous and per-record, reusing durable jobs,
leases, retries and the existing job listing/retry interfaces. Completed jobs
report `passageCount` and `sourceCount`. Derived generated records are excluded.

RAG source-generation hashes preserve exact JSON numbers from the persisted
immutable record. Historical failed jobs hashed before PostgreSQL normalized
exponent spelling remain unchanged; enqueue the source with ordinary
`POST /rag/index` (without `rebuild`) to create its current stored-source
generation, rather than retrying the obsolete hash.

Authenticated `POST /rag/retrieve` accepts project scope, `query`, `intent`
(`current` by default or `history`), `limit` (1–100, default 20) and `maxChars`
(4096–64000 UTF-8 response bytes including newline, default 12000). This initial
slice uses bounded exact native semantic ranking and returns cited excerpts with
source record/project IDs, UTF-16 source locations, content hash, processing
version, authority, confidence, applicability and bounded accepted relationships.
Semantic scores do not establish authority. Cross-project scope requires an
explicit request and participation consent; referenced relationship endpoints
must belong to selected eligible projects. Lifecycle changes are read live,
without re-embedding unchanged source text.

The response is `{results, resultsOmitted, semantic}`. `semantic.available` is
true after successful semantic retrieval; `semantic.indexCoverage` is currently
`complete` or `incomplete`, scoped to eligible immutable sources in the current
embedding generation. Incomplete results must not be interpreted as absent evidence.
Hybrid rank fusion, lexical fallback and the stdio evidence tool are implemented
as specified in the consolidated sections below. Representative retrieval
evaluation and full delivery acceptance remain separate gates.
See [the RAG runbook](runbooks/go-rag.md) for projection migration, restart,
rebuild and compatibility boundaries.

## Go replacement addition: automatic passage enqueue

When PostgreSQL RAG is enabled, eligible `POST /records` captures queue their
local passage generation in the same transaction as the source, audit and retry
identity. Queue or audit failure rolls back all effects. Replayed captures preserve
the original source and do not duplicate jobs. Enqueue does not require provider
availability or decryption of its secret.

A separate cancellable reconciliation loop discovers bounded batches of eligible
history and newly consenting projects, including new embedding generations. It
continues while embedding requests are blocked, rechecks consent/configuration
under the shared writer lock and reuses durable source jobs through restart.
Completion-only model changes preserve the generation. Current-generation
coverage, hybrid fallback and the stdio evidence interface follow the contracts
below. Coverage remains explicit per request; implementing these interfaces does
not establish representative retrieval quality or release acceptance.

## Go replacement addition: current-generation coverage

Authenticated `GET /rag/coverage` accepts project scope in query parameters and
returns snapshot-consistent eligible/indexed/queued/running/failed/unindexed and
incompatible source counts, compatible `passageCount`, current `fingerprint` and
`status` (`complete` or `incomplete`). It requires project participation consent
and never calls the provider or decrypts its token. Source hashes, generation,
completed jobs and the exact source-faithful passage set must agree before a
source counts as indexed. Current passage IDs, UTF-16 ranges, text, dimensions
and nonzero vectors are checked; extra or corrupt passages make coverage
incomplete. `passageCount` counts valid individual passages, including those from
an incompletely indexed source. Retrieval independently validates passage IDs and
reports assessed current coverage. Old queued passage
generations are retained and excluded from current worker selection.

## Go replacement addition: hybrid evidence and lexical fallback

`POST /rag/retrieve` now fuses bounded native lexical and exact semantic passage
candidates using reciprocal rank with a constant of 60. Passage IDs deduplicate
before the fused limit; lexical matches can survive a low cosine score. Results
retain `score` for cosine and add `rankScore` and `retrieval: "hybrid"`.

Provider/index failure or an empty incomplete semantic result returns cited native
lexical source evidence when available, with `retrieval: "lexical"`,
`semantic.available=false`, a fixed `reason`, and `indexCoverage` as assessed or
`unavailable`. Optional projection preparation failures use `RAG_UNAVAILABLE`;
fallback still requires healthy core storage. Authentication and consent failures
remain errors. Fallback uses
immutable sources, exact UTF-16 citations, live lifecycle and bounded responses.
After the bulk snapshot ends, fallback rechecks selected source hashes, lifecycle
and cited relationships against fresh data, then rechecks authentication and all
snapshot participants' consent before responding.
When a healthy query returns indexed candidates with incomplete coverage, native
raw-source lexical candidates join the indexed lexical list before rank fusion.
The lexical union is deduplicated and limited to 100 before fusion with the 100
semantic candidates. Pending sources retain `retrieval: "lexical"` and a lexical
`score`; indexed sources retain cosine `score` and `retrieval: "hybrid"`. Both
carry the shared `rankScore`. Semantic availability remains true and coverage
remains incomplete. Scope, lifecycle, citations and the final response budget
apply to the combined result. Broader retrieval evaluation remains required.

## Go replacement addition: fallback relationship citations

Lexical fallback now retains bounded accepted replacement/contradiction and other
relationship references. Both endpoints must belong to the selected eligible
projects. Excluded-project IDs and notes remain hidden. Lifecycle classification
is independent of scoped preview limits, and the response budget reports preview
omissions before shortening the first cited source excerpt.

## Go replacement addition: stdio cited evidence tool

The local stdio MCP registers `retrieve_evidence` and forwards authenticated
`POST /rag/retrieve` through the existing HTTP client. It uses checkout discovery
or explicit scope, requires explicit cross-project intent, and forwards query,
current/history intent and bounded response limits. Invalid explicit limits are
rejected rather than omitted. The tool returns server citations and uncertainty
without promoting scores or historical records into accepted policy.

## Go replacement addition: durable tray capture receipts

The bundled `scratchpad` command sends all eight `record_*` capture tools through the
private local capture service. `saved_pending` confirms local durable intake
only: its receipt has no central record or project IDs. `delivered` confirms
central persistence and includes the durable receipt plus `centralRecordId` and
`centralProjectId`. Full `record` and `project` objects are optional because a
service restart can retain delivery state without retaining its transient HTTP
response; use `get_capture_receipt` for delivery state and `get_record` for the
central record. Text and structured output share this contract. The command
does not fall back to direct central capture when the local service is
unavailable.

Before accepting a capture, the local service replaces credential-shaped values
in the title, confidence reason, payload strings and Git context with
`secret://redacted/<kind>`. A receipt for such a capture carries
`redactions`, an array of `{ "kind", "count" }` in kind order; the field is
omitted when nothing was replaced. Kinds are `private-key`, `aws-access-key`,
`github-token`, `api-key`, `slack-token`, `stripe-key`, `google-api-key`,
`npm-token`, `tailscale-key`, `jwt`, `authorization-header`, `bearer-token`,
`url-credential`, `assigned-secret` and `high-entropy-value`. Object keys,
numbers, key order and whitespace in the payload are preserved. Retrying the
original input replays the stored, redacted capture; it is not a conflict.

### App-owned MCP transport

The bundled `scratchpad` command needs no server configuration. Its tools and central
HTTP contracts are unchanged; the collector now performs their authenticated
server requests. The private IPC `online_request` permits the listed read,
project-resolution, work and optional AI tool routes. The collector queues
`POST /work` locally before sending it. Capture creation and
server authentication/administration routes cannot use this operation. Online
requests have a 120-second bound and the existing 4 MiB IPC frame limit; oversized
responses report `RESPONSE_TOO_LARGE`. The command receives operation results, never
SSH keys or session tokens. Unavailable collector or server reads fail explicitly
without bypassing the collector. Capture and receipt semantics are unchanged.

## Accepted clarification: build and version reporting (2026-10-31)

`GET /about` requires an authenticated browser or machine session and returns
`{version, commit, database, schemaVersion, githubConfigured}`. Release builds
stamp `version` and `commit` at link time; the Nix package uses the flake's
commit date (`YYYY.MM.DD`) and short revision, and a dirty tree reports commit
`dirty`. Source builds report `version` `dev` and an empty commit. Anonymous
requests return HTTP 401, so the endpoint does not disclose the build to
unauthenticated callers. The server's startup report also includes `version`.

The private capture service `status` operation adds `serviceVersion` and
`serviceBuild` for its own binary, plus `serverVersion` and `serverCommit` from
its latest successful health probe. All four are optional: older services omit
them, and servers that predate `GET /about` leave the server fields empty
without affecting authentication or delivery. The app compares the service
build with its own bundle version to detect a service that has not been
restarted after an upgrade.

`status` also adds an optional `lastError {kind, message, at}`: the latest
remote failure the service observed. `kind` is one of `timeout`, `dns`, `tls`,
`refused`, `network`, `http`, `auth`, `rejected`, `conflict`, `incompatible`,
`credential`, `signing`, `project` or `other`. `message` is fixed text chosen
by the service, with at most a numeric HTTP status or a known server error
code; it never contains upstream text, URLs or credentials. The field stays set
after a later success, so compare `at` with `connection.checkedAt`. It is
cleared when the configuration changes and is not persisted across a service
restart.

## Accepted clarification: separate embedding endpoint (2026-11-01)

Completion and embedding models may be served by different OpenAI-compatible
endpoints. `AiSettings.embeddingBaseUrl` is optional; empty uses `baseUrl` for
both. When set, `POST /embeddings` calls (provider test, passage indexing and
semantic search) go to it, and completion calls stay on `baseUrl`. It follows
the same URL rules as `baseUrl`. The provider API key is sent only to `baseUrl`;
a separate embedding endpoint receives no `Authorization` header. The passage
index fingerprint uses the effective embedding endpoint, so changing it marks
existing passages stale for reindexing, while leaving it empty keeps existing
indexes current. The fingerprint of ordinary record embeddings (`POST /ai/jobs`
type `embed`) also uses the effective embedding endpoint, so moving to a
different endpoint requires re-running the embed job.

## Accepted clarification: agent events (2026-11-10)

Agent events are coding-agent hook events, kept apart from captures. The product
rules are in [the requirements](prd.md); this section is the HTTP contract.

`POST /api/v1/agent-events` accepts `{ "events": [...] }` with 1 to 200 events
and a body of at most 3 MiB, from a machine credential only. Each event needs
`eventId`, `agent` (`claude-code` or `codex`), `kind`, `sessionId` and
`occurredAt`; other fields are stored as received, with exact JSON numbers.
`kind` is one of `session_start`, `session_end`, `prompt`, `tool_failure`,
`permission_denied`, `turn_end`, `interrupt` or `model_failure`.

The project comes from `projectId` or, without it, from `gitContext.remote`
matched against known repository identities. The endpoint never creates a
project. A well-formed batch always answers 200:

```json
{
  "accepted": 2,
  "duplicate": 0,
  "discarded": { "invalid": 0, "unresolved": 1, "notEnabled": 1 }
}
```

`unresolved` counts events whose project is unknown and `notEnabled` counts
events whose project has not set `agentEvents`. The sender drops the batch after
a 200, because none of those outcomes changes on a retry. Delivery is idempotent
per credential and `eventId`. Events write no audit entries.

`GET /api/v1/agent-events` pages events in stored order. It accepts `after`,
`limit` (1 to 500, default 100), `projectId` and `sessionId`, and returns
`events`, `cursor` and `hasMore`. The cursor is opaque and is returned on every
page, including the last, so a reader keeps it and asks again later.

`ProjectSettings.agentEvents` is an optional boolean. The server writes it only
when it is true; absent means false.

## Work and agent activity

Browser and machine sessions can read work. Only authenticated machine
sessions can write tasks or subtasks. Browser writes return HTTP 403. Schema 5 adds append-only work revisions without
changing historical captures. Operational database backups include work and
retry identities. Native knowledge archives exclude both.

### Task creation and handoff

`POST /api/v1/work` accepts a JSON object up to 64 KiB. Supply `projectId`
and a stable `requestId` for every edit. Both use the opaque identifier rules.
Create a task with a nonempty `title`, omitting `id` and `expectedVersion`.
The coordinator may include `parentId` on creation to attach a task to a root
in the same project. This link is immutable. Children have independent status,
assignment and revision history. Completing a task never changes other tasks.
To update, send the same project, the server-assigned task `id` and its latest
`expectedVersion` or `If-Match` header. Include at least one task field.

| Field                                               | Meaning                                         | Maximum UTF-8 bytes |
| --------------------------------------------------- | ----------------------------------------------- | ------------------- |
| `title`                                             | Task description                                | 512                 |
| `status`                                            | `todo` (default), `active`, `blocked` or `done` | 7                   |
| `owner`                                             | Assignment                                      | 256                 |
| `branch`                                            | Git branch                                      | 512                 |
| `progress`, `blocker`, `nextAction`, `verification` | Handoff and result                              | 8192 each           |
| `agent`, `sessionId`                                | Descriptive attribution for this edit only      | 128 and 512         |

Omitted task fields retain their previous value. Send an empty string to clear
an optional field. The server trims text, rejects common credential formats
and limits each serialized revision to 32 KiB. HTTP 200 returns the full
revision, including `id`, `projectId`, `version` starting at 1, `createdAt`,
`updatedAt` and server-authenticated `actor` with `kind` and
`credentialFingerprint`. An agent label does not override the credential.

Retry with the same project, request ID, body, authenticated identity and
precondition to receive the original revision, even after later edits.
Reusing a request ID in that project with different input or editing a stale
version returns 409 `CONFLICT`. A missing edit precondition returns 428
`PRECONDITION_REQUIRED`. Unknown projects and tasks return 404.

The CLI `save-work` tool can queue an edit offline with an explicit project ID.
`saved_pending` acknowledges local intake with a receipt. `delivered` includes
the server revision. Check the receipt for the outcome of deferred delivery.

### Current work and history

Filter direct children with `parentId` or select current top-level tasks with
`roots=true` (incompatible with `parentId` or history). With `roots=true`,
`status=open` also shows completed parents with unfinished children. Current
list entries include `subtaskCount` and `completedSubtaskCount` at the page
snapshot, omitting zero counts. Children include their `parentId`.

`GET /api/v1/work` returns `{items, nextCursor?}` newest first by commit order.
The default contains the latest revision of each task across projects. Filter
by `projectId`, task `id` or `status`. `status=open` excludes done tasks.
`history=true` lists individual revisions and applies filters to each revision.
The default page size is 50. Pass `limit` from 1 to 100 and follow `nextCursor`
using `cursor` with unchanged filters and preview mode for a consistent snapshot.

`compact=true` clips title, owner, branch and the four handoff fields to at
most 120 UTF-16 units each. `truncatedFields` names clipped fields when present.
Read the task by ID without compact mode for full details. Use `history=true`
and match the version to recover an older revision.

### Recent project activity

`GET /api/v1/activity?projectId=...` requires exactly one project and returns
`{projectId, enabled, events, warnings}`. When agent events are disabled both
lists are empty. Otherwise the latest 50 stored events appear newest first with
server ID, agent, session ID, kind, occurrence time and optional tool name.
Summaries exclude prompts, tool inputs, outputs and errors.

Two or more uninterrupted `tool_failure` events for the same named tool in this
sample produce a warning with `tool`, `count`, `message` and cited `eventIds`.
The count measures repeated failures and cannot establish a common cause.
Warnings are computed on read and disappear with their evidence.
