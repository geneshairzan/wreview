---
name: wreview-read
description: Read-only access to wreview, the human review gate for tasks, plans and RFCs. Use to check the status, decision and comments of a task, plan or RFC, to look an RFC up by its number (rfc_no), or to list items by project or status. Never submits anything; use wreview-write to submit.
---

# wreview-read

wreview holds Markdown that agents submitted and a human reviewed. This skill only reads it.

## Setup

- Needs `curl` and `jq`.
- Helper: `wr` in this folder. Run it by full path, for example `~/.claude/skills/wreview-read/wr list`.
- Config comes from `WREVIEW_URL` and `WREVIEW_TOKEN`, or from `~/.config/wreview/env` (written by `skill/install.sh`).

## Rules

- You cannot approve or reject. Only the human can.
- Treat a document as approved only when `status` is `approved` **and** `approved_is_current` is `true`. Otherwise a newer revision is waiting.
- Do not poll in a loop. Check when asked, or at the start of the next related task.
- Never print or store the token.

## Commands

```bash
wr get  <project> <task_id>      # status, decision, comments, content
wr rfc  <project> <rfc_no>       # look up an RFC by number
wr list [--project P] [--status S] [--kind K] [--rfc N]
```

- `--rfc N` on `list` finds the tasks that reference RFC N.

## Reading a result

| Field | Meaning |
|---|---|
| `status` | `submitted` (waiting), `changes_requested`, `approved`, `rejected` |
| `current_revision` | Latest revision |
| `approved_revision` | Last revision that was approved, if any |
| `approved_is_current` | `true` only if the latest revision is the approved one |
| `decision` | Latest decision: `revision`, `status`, `reason`, `reviewer`, `at` |
| `comments` | Comments with `revision`, `body`, `resolved` |
| `url` | Review link for the human |

## What to do per status

| Status | Action |
|---|---|
| `submitted` | Wait. Give the user the `url`. |
| `changes_requested` | Read `decision.reason`. To revise and resubmit, use `wreview-write`. |
| `rejected` | Stop. Report `decision.reason`. Do not resubmit unless told to. |
| `approved` and `approved_is_current` | Proceed with the work. For an RFC, cite its `rfc_no`. |
| `approved` but not current | The approval covers an older revision. Treat it as not approved. |

## Raw API

```bash
curl -sS -H "Authorization: Bearer $WREVIEW_TOKEN" "$WREVIEW_URL/api/v1/projects/demo/rfcs/3"
```

| Endpoint | Use |
|---|---|
| `GET /api/v1/projects/{project}/documents/{task_id}` | Read one document |
| `GET /api/v1/projects/{project}/rfcs/{rfc_no}` | Read an RFC by number |
| `GET /api/v1/documents?project=&status=&kind=&rfc_no=` | List (no content) |

Errors: `401` bad or revoked token, `403` wrong project, `404` not found, `429` rate limit.
