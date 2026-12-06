<div align="center">

# wreview

**Agents write. You decide.**

A review gate for tasks, plans and RFCs that agents submit as Markdown.<br/>
Approve, reject or comment from any device. Agents read your decision back by task id or RFC number.

[![Go](https://img.shields.io/badge/Backend-Go-00ADD8?style=flat-square&logo=go&logoColor=white)](app/backend)
[![React](https://img.shields.io/badge/Frontend-React_+_Vite-61DAFB?style=flat-square&logo=react&logoColor=black)](app/frontend)
[![PostgreSQL](https://img.shields.io/badge/DB-PostgreSQL-4169E1?style=flat-square&logo=postgresql&logoColor=white)](app/db/migrations)
[![Auth](https://img.shields.io/badge/Sign--in-SENTRA_OIDC_+_PKCE-0EA5E9?style=flat-square)](#sign-in)
[![Docker](https://img.shields.io/badge/Deploy-Docker-2496ED?style=flat-square&logo=docker&logoColor=white)](app/Dockerfile)

[**Quick start**](#quick-start) · [**Connect an agent**](#connect-an-agent) · [**How it works**](#how-it-works) · [**API**](#api) · [**Deploy**](#deploy)

</div>

---

## Why

Agents produce plans and RFCs faster than anyone can track them. wreview gives every one of them a home with a clear gate:

| Without wreview | With wreview |
|---|---|
| Plans live in chat history and loose files | One inbox, grouped by project |
| "Is this approved?" means searching | `approved_is_current` answers it |
| An edit after approval goes unnoticed | A new revision puts the document back in review |
| Feedback is copied by hand | Your comment reaches the agent through the API |

## How it works

```mermaid
flowchart LR
  A([Agent]) -- "Markdown<br/>POST /api/v1/documents" --> W[(wreview)]
  W --> D[Dashboard]
  D -- "approve / reject / comment" --> W
  A -- "GET by task_id or rfc_no" --> W
```

Every document moves through four states. A decision always applies to one revision.

```mermaid
stateDiagram-v2
  [*] --> submitted
  submitted --> approved: approve
  submitted --> rejected: reject (reason)
  submitted --> changes_requested: comment
  approved --> submitted: new revision
  rejected --> submitted: new revision
  changes_requested --> submitted: new revision
```

| Field the agent reads | Meaning |
|---|---|
| `status` | `submitted`, `changes_requested`, `approved`, `rejected` |
| `approved_is_current` | `true` only when the latest revision is the approved one |
| `decision` | Latest decision with reason, reviewer and revision |
| `comments` | Reviewer feedback |
| `url` | Link for the human |

## Features

| | |
|---|---|
| **Markdown in, review out** | Agents submit `.md`. Each revision is stored in full and never changes. |
| **Diff view** | Compare any revision with the one before. |
| **RFC numbers** | Each project numbers its RFCs (`RFC-0001`). Tasks can reference one. Look up by number later. |
| **Safe approvals** | A decision is tied to one revision. Agents can never approve. |
| **Sticky actions** | Approve and Reject stay at the bottom of long documents. |
| **Scoped API tokens** | Read or write, one project or all, with expiry and revoke. Stored as a hash. |
| **Single sign-on** | SENTRA with PKCE. No passwords stored. |
| **Light and dark** | Follows the system, with a switch. Works on a phone. |
| **Agent skills** | `wreview-read` and `wreview-write`, one installer. |

## Quick start

Needs Docker and Node 20+. Go is optional: without it the backend runs in a container.

```bash
script/dev.sh
```

Open <http://localhost:5173> and choose **Local dev sign-in** (available only when `APP_URL` is localhost).

| Part | Command |
|---|---|
| Frontend build | `cd app/frontend && npm run build` |
| Backend tests (need Postgres) | `cd app/backend && DATABASE_URL=postgres://... go test ./...` |
| Image | `docker build -t wreview ./app` |

## Connect an agent

1. In wreview open **Settings** and create a token with **Write** access.
2. Install the skills once per machine:

```bash
git clone https://github.com/geneshairzan/wreview.git
cd wreview
WREVIEW_URL=https://your-wreview-host WREVIEW_TOKEN=wr_... skill/install.sh
```

3. Tell the agent: *"submit this plan to wreview as an RFC in project demo"* or *"check wreview for RFC 3"*.

Details: [`skill/README.md`](skill/README.md).

## API

Every write is one request. Use an `Idempotency-Key` so a retry is safe.

```bash
curl -X POST "$WREVIEW_URL/api/v1/documents" \
  -H "Authorization: Bearer $WREVIEW_TOKEN" \
  -H "Idempotency-Key: $(uuidgen)" \
  -H "Content-Type: application/json" \
  -d '{"project":"demo","task_id":"plan-1","kind":"rfc","content":"# Plan\n\nStep one."}'
```

| Endpoint | Use |
|---|---|
| `POST /api/v1/documents` | Create or update `{project, task_id, content, kind?, rfc_no?, base_revision?}` |
| `GET /api/v1/projects/{project}/documents/{task_id}` | Read one document |
| `GET /api/v1/projects/{project}/rfcs/{rfc_no}` | Read an RFC by number |
| `GET /api/v1/documents?project=&status=&kind=&rfc_no=` | List, without content |

| Rule | Detail |
|---|---|
| `base_revision` | Required on update. A stale value returns `409` with `current_revision`. |
| `rfc_no` | Server-assigned for `kind: rfc`. On a task it references an RFC in the same project. |
| Same content again | Creates no new revision. |
| Limits | 1 MiB per document. Rate limit per token. |

## Sign-in

Identity comes from SENTRA (OAuth 2.0 authorization code with PKCE `S256`). Only users with the `review` permission, through the `reviewer` role, get a session.

| In SENTRA, service `wreview` | Effect |
|---|---|
| Permission `review`, role `reviewer` | Can sign in and review |
| Callback `<APP_URL>/auth/callback`, post-logout `<APP_URL>/` | Where SENTRA returns |
| Public service (no secret) | Sign-in uses PKCE alone |

Register it once, from any machine that can reach SENTRA:

```bash
docker run --rm -e SENTRA_URL -e SENTRA_API_KEY -e APP_URL wreview ./server sentra-setup
```

If SENTRA marks the new service confidential, make it public in SENTRA, or set `SENTRA_CLIENT_SECRET`.

## Deploy

One Docker image and a managed PostgreSQL. Migrations run at start. The container listens on `PORT` (default `8080`) and answers `GET /healthz`.

| Variable | Purpose | Default |
|---|---|---|
| `DATABASE_URL` | PostgreSQL connection string | Required |
| `APP_URL` | Public `https` URL. Every redirect and review link uses it | Required |
| `SENTRA_URL` | SENTRA base URL | Required |
| `SENTRA_CLIENT_ID` | SENTRA service id | `wreview` |
| `SENTRA_CLIENT_SECRET` | Only for a confidential service | Empty |
| `PORT` | Listen port | `8080` |
| `SESSION_HOURS` | Session length | `12` |
| `RATE_LIMIT_READ_PER_MIN`, `RATE_LIMIT_WRITE_PER_MIN` | Per token, `0` turns off | `600`, `120` |
| `SMTP_*`, `MAIL_FROM`, `NOTIFY_EMAIL` | Email on new submissions (optional) | Off |

Full list with comments: [`app/.env.example`](app/.env.example). Never set `DEV_LOGIN` in production.

## Security

- Agent tokens cannot reach any review endpoint. Only a signed-in person can approve or reject.
- Tokens and sessions are stored as hashes. A token is shown once.
- Submitted Markdown is not rendered as HTML, and the page cannot load remote images.
- State-changing review calls check the request origin.
- Content may be sensitive. Choose the hosting region and retention before you deploy.

## Project layout

```
.
├── app/
│   ├── backend/      Go API (cmd/server, internal/wr)
│   ├── frontend/     React + Vite dashboard and landing page
│   ├── db/           SQL migrations
│   └── Dockerfile
├── skill/            Agent skills, shared helper and installer
├── script/dev.sh     Local development
└── docs/             PRD and structure
```

Requirements and decisions: [`docs/prd.md`](docs/prd.md).
