# PRD: wreview

| Field | Value |
|---|---|
| Owner | Genesha Irzan |
| Status | Draft |
| Last updated | 2026-12-06 |

## 1. Problem

- Agents produce tasks, plans and RFCs as Markdown. Today there is no single place to review them.
- The owner must review from anywhere, then let agents check the decision later by `rfc_no`.

## 2. Goals and non-goals

| Goals | Non-goals |
|---|---|
| Agents read and write documents through an API | A full task tracker (JIRA stays the tracker) |
| Human reviews in a web dashboard: approve, reject, comment | Agents approving anything |
| Full revision history per document | Attachments and images (v1) |
| Cloud deploy, reachable anywhere | Multi-reviewer workflows (v1) |
| Agent skill that explains the API | Realtime push to agents (v1: polling) |

## 3. Users

| User | Need |
|---|---|
| Reviewer (owner) | See pending items, read the diff, approve, reject or comment, from any device |
| Agent or client | Submit Markdown, read back the decision and comments, look up an RFC by number |

## 4. Decisions taken

| ID | Decision |
|---|---|
| D1 | Build fresh in Go + React. Use dnotes only as a design reference (PKCE, tokens, idempotency, skill). |
| D2 | Plan and RFC are the same kind. Two kinds exist: `task` and `rfc`. Revisit if their lifecycles diverge. |
| D3 | Approval binds to one revision. A new revision after approval marks the old one `superseded` and returns the document to `submitted`. |
| D4 | Solo reviewer for v1. Every decision stores `reviewer_id`. |
| D5 | Sign-in is Sentra OIDC with PKCE `S256`, same pattern as dnotes. |

## 5. Data model

| Field | Rule |
|---|---|
| `project` | Slug: lowercase, trimmed, `a-z0-9-`. Created on first use. |
| `task_id` | Supplied by the agent. Unique within a project. A repeat write creates a new revision. |
| `kind` | `task` or `rfc`. Default `task`. |
| `rfc_no` | Allocated by the server for kind `rfc`, per project (for example `RFC-0001`). A task may reference one. Lookup key: `project` + `rfc_no`. |
| `content` | Markdown. Each revision is stored in full and is immutable. Diff is computed on display. |
| `status` | `submitted`, `changes_requested`, `approved`, `rejected`, `superseded`. |
| Decision | Status, reason, `reviewer_id`, revision, timestamp. |
| Comment | Document-level, per revision, with resolved flag. |

Minimum agent payload: `{task_id, project, content, rfc_no?}`.

## 6. Requirements

| ID | Requirement | Priority |
|---|---|---|
| R1 | Agent creates or updates a document by `{task_id, project, content, rfc_no?}`; project is created if missing | Must |
| R2 | Every update stores a new immutable revision; UI shows history and diff | Must |
| R3 | Server allocates `rfc_no` for kind `rfc`; agent reads a document by `project` + `rfc_no` | Must |
| R4 | Reviewer approves, rejects or comments in the UI | Must |
| R5 | Approval and rejection are bound to a revision (D3) | Must |
| R6 | Agent tokens can never approve or reject; only a signed-in human can | Must |
| R7 | Agent read returns status, approved revision, current revision, decision reason and comments | Must |
| R8 | API tokens: created in the UI, shown once, stored as hash, scoped read and write, optionally per project, revocable, with expiry and last-used | Must |
| R9 | Sentra sign-in for the dashboard; no passwords stored | Must |
| R10 | Optimistic locking: write sends `base_revision`; a stale value returns 409 | Must |
| R11 | `Idempotency-Key` header on writes | Must |
| R12 | Markdown is sanitised on render; raw HTML is stripped | Must |
| R13 | `skill/` folder: SKILL.md plus a small CLI or curl recipes; covers submit, poll, and what to do on `changes_requested` and `rejected` | Must |
| R14 | Audit log of writes, decisions and token events | Should |
| R15 | Rate limits per token | Should |
| R16 | Notification when a document is submitted | Should |
| R17 | Inbox view filtered by project and status | Should |
| R18 | Heading-anchored comments | Could |
| R19 | Optional `external_ref` field (for example a JIRA key) | Could |
| R20 | Docker image and managed Postgres; migrations run at start | Must |

## 7. Acceptance criteria

- R1: `POST` with an unknown project creates the project and a revision 1; a repeat with the same `task_id` creates revision 2.
- R3: two RFCs in one project get different `rfc_no`; a read by `project` + `rfc_no` returns the right document.
- R5: approve revision 3, then submit revision 4: revision 3 shows `superseded`, the document shows `submitted`, the read returns `approved_revision: 3`, `current_revision: 4`.
- R6: a request with an agent token to the approve or reject endpoint returns 403.
- R7: after `changes_requested`, the agent read includes the reason and every unresolved comment.
- R8: the token value is visible once; the database holds only a hash; a revoked token returns 401.
- R10: a write with an old `base_revision` returns 409 and changes nothing.
- R11: the same `Idempotency-Key` sent twice creates one revision.
- R12: a document containing `<script>` renders without executing it.
- R13: an agent with only the skill can submit a document and read its decision.

## 8. Risks and dependencies

| Item | Impact | Mitigation |
|---|---|---|
| Content is operationally sensitive (government and defense clients) | Data exposure in the cloud | Decide region, encryption and retention before deploy; per-project token scope; skill tells agents not to submit employee personal data |
| Project typo creates duplicate projects | Split history | Slug normalisation; optional project-scoped tokens |
| Sentra service and callback URL must exist | No sign-in in cloud | Setup script modelled on dnotes `sentra:setup` |
| Fresh Go build re-implements PKCE and tokens | More effort than a fork | Copy dnotes design; keep scope to R1-R13 |
| D2 may not hold | Rework of the model | Keep `kind` a column, not a table split |

## 9. Open questions

- Hosting target, region and retention period.
- Notification channel for R16 (email, push or Slack).
- Does a task also go through review, or only an RFC? Current assumption: both use the same flow.
- Revisit D2 when real plans and RFCs differ.
