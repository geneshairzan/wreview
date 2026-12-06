---
name: wreview-write
description: Submit or update a task, plan or RFC (Markdown) in wreview for human review. Use when asked to submit, send for review, create or revise a task, plan or RFC in wreview. To check a decision or look up an RFC by number, use wreview-read.
---

# wreview-write

wreview is a review gate. You submit Markdown. A human approves, rejects or comments in a dashboard. Reading the result is the job of `wreview-read`.

## Setup

- Needs `curl` and `jq`.
- Helper: `wr` in this folder. Run it by full path, for example `~/.claude/skills/wreview-write/wr submit ...`.
- Config comes from `WREVIEW_URL` and `WREVIEW_TOKEN`, or from `~/.config/wreview/env` (written by `skill/install.sh`). The token needs write access.

## Rules

- You cannot approve or reject. Only the human can. Never try.
- After submitting, give the user the review `url` and stop. Do not poll in a loop.
- Do not submit employee personal data (salaries, performance, personal details). Client data and reports are allowed.
- Never print or store the token in documents, commits or logs.
- Do not submit secrets, tokens or credentials inside the Markdown.

## Model

| Field | Rule |
|---|---|
| `project` | Slug `[a-z0-9-]`, max 63. Lowercased. Created on first use. Reuse the exact same slug; a typo creates a second project. |
| `task_id` | Your own stable id, unique per project, `[A-Za-z0-9._:-]`, max 128. Same id = new revision of the same document. |
| `kind` | `task` (default) or `rfc`. A plan is an `rfc`. Cannot change later. |
| `rfc_no` | For `rfc`: allocated by the server, you cannot choose it. For `task`: optional reference to an RFC in the same project. |
| `content` | Markdown, max 1 MiB. Raw HTML is not rendered. |
| `base_revision` | Required when updating: the `current_revision` you last read. A stale value returns 409. |

## Command

```bash
wr submit <project> <task_id> <file.md> [--kind task|rfc] [--rfc N] [--base N]
```

- On an existing document `submit` reads the current revision for you. Pass `--base N` when you edited from a copy you read earlier, so a concurrent change is not overwritten.
- Resubmitting identical content creates no new revision (`revision_created: false`).
- Output has `status`, `current_revision`, `rfc_no` and the review `url`. For a new RFC, report the `rfc_no` to the user.

## Revising after feedback

1. Read the decision with `wreview-read` (`wr get <project> <task_id>`).
2. Change the Markdown to address `decision.reason` and the unresolved `comments`.
3. `wr submit` again. The document returns to `submitted` for another review.

## Raw API

Every write is one request. Use an `Idempotency-Key` so a retry is safe.

```bash
curl -sS -X POST "$WREVIEW_URL/api/v1/documents" \
  -H "Authorization: Bearer $WREVIEW_TOKEN" \
  -H "Idempotency-Key: $(uuidgen)" \
  -H "Content-Type: application/json" \
  -d "$(jq -Rs --arg p demo --arg t T-1 '{project:$p, task_id:$t, content:.}' plan.md)"
```

Body: `{project, task_id, content, kind?, rfc_no?, base_revision?}`.

Errors: `401` bad or revoked token, `403` read-only token or wrong project, `409` stale `base_revision` (body has `current_revision`), `429` rate limit.
