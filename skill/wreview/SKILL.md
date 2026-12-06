---
name: wreview
description: Submit tasks, plans and RFCs (Markdown) to the wreview dashboard for human review, then read back the decision and comments. Use when asked to submit, update or check a task, plan or RFC in wreview, or to look something up by RFC number.
---

# wreview

wreview is a review gate. You submit Markdown. A human approves, rejects or comments in a dashboard. You read the result back.

## Setup

| Variable | Meaning |
|---|---|
| `WREVIEW_URL` | Base URL of the service, no trailing slash |
| `WREVIEW_TOKEN` | API token (`wr_...`), created by the reviewer under Settings |

- Needs `curl` and `jq`.
- Use the helper next to this file: `wr` (run `./wr help`). Copy this folder to `~/.claude/skills/wreview/` to install.

## Rules

- You cannot approve or reject. Only the human can. Never try.
- A document is approved only when `status` is `approved` **and** `approved_is_current` is `true`. Otherwise a newer revision is waiting.
- After submitting, report the review `url` to the user and stop. Do not poll in a loop. Check again only when asked, or at the start of the next related task.
- Do not submit employee personal data (salaries, performance, personal details). Client data and reports are allowed.
- Never print or store the token in documents, commits or logs.

## Model

| Field | Rule |
|---|---|
| `project` | Slug `[a-z0-9-]`, max 63. Lowercased. Created on first use. Reuse the exact same slug; a typo creates a second project. |
| `task_id` | Your own stable id, unique per project, `[A-Za-z0-9._:-]`, max 128. Same id = new revision of the same document. |
| `kind` | `task` (default) or `rfc`. A plan is an `rfc`. Cannot change later. |
| `rfc_no` | For `rfc`: allocated by the server, you cannot choose it. For `task`: optional reference to an RFC in the same project. |
| `content` | Markdown, max 1 MiB. |
| `base_revision` | Required when updating: the `current_revision` you last read. A stale value returns 409. |

## Commands

```bash
./wr submit <project> <task_id> <file.md> [--kind task|rfc] [--rfc N] [--base N]
./wr get    <project> <task_id>          # status, decision, comments, content
./wr rfc    <project> <rfc_no>           # look up an RFC by number
./wr list   [--project P] [--status S] [--kind K] [--rfc N]
```

- `submit` on an existing document reads the current revision for you. Pass `--base N` when you edited from a copy you read earlier, so a concurrent change is not overwritten.
- Resubmitting identical content creates no new revision.

## Reading a result

`get` and `rfc` return:

| Field | Meaning |
|---|---|
| `status` | `submitted` (waiting), `changes_requested`, `approved`, `rejected` |
| `current_revision` | Latest revision |
| `approved_revision` | Last revision that was approved, if any |
| `approved_is_current` | `true` only if the latest revision is the approved one |
| `decision` | Latest decision: `revision`, `status`, `reason`, `reviewer`, `at` |
| `comments` | All comments with `revision`, `body`, `resolved`. Act on the unresolved ones. |
| `url` | Review link for the human |

## What to do per status

| Status | Action |
|---|---|
| `submitted` | Wait. Tell the user the review link. |
| `changes_requested` | Read `decision.reason` and the unresolved `comments`. Revise the Markdown, then `submit` again. |
| `rejected` | Stop. Report `decision.reason` to the user. Do not resubmit unless told to. |
| `approved` and `approved_is_current` | Proceed with the work. For an RFC, cite its `rfc_no`. |
| `approved` but not current | The approval covers an older revision. Treat it as not approved. |

## Raw API

Every write is one request. Use an `Idempotency-Key` so a retry is safe.

```bash
curl -sS -X POST "$WREVIEW_URL/api/v1/documents" \
  -H "Authorization: Bearer $WREVIEW_TOKEN" \
  -H "Idempotency-Key: $(uuidgen)" \
  -H "Content-Type: application/json" \
  -d "$(jq -Rs --arg p demo --arg t T-1 '{project:$p, task_id:$t, content:.}' plan.md)"
```

| Endpoint | Use |
|---|---|
| `POST /api/v1/documents` | Create or update `{project, task_id, content, kind?, rfc_no?, base_revision?}` |
| `GET /api/v1/projects/{project}/documents/{task_id}` | Read one document |
| `GET /api/v1/projects/{project}/rfcs/{rfc_no}` | Read an RFC by number |
| `GET /api/v1/documents?project=&status=&kind=&rfc_no=` | List (no content) |

Errors: `401` bad or revoked token, `403` read-only or wrong project, `409` stale `base_revision` (body has `current_revision`), `429` rate limit.
