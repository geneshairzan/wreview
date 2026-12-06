# Project structure

```
.
├── docs/
│   ├── prd.md          product requirements
│   ├── structure.md    this file
│   ├── raw/            immutable sources (LLM reads, never edits)
│   │   └── <topic>/YYYY-MM-DD-slug.md
│   └── wiki/           compiled knowledge (LLM owns)
│       ├── index.md    global index, created on first ingest
│       ├── log.md      append-only operation log, created on first ingest
│       └── <topic>/<article>.md
└── app/                the application
```

## Folder rules

| Path | Owner | Rule |
|---|---|---|
| `docs/prd.md`, `docs/structure.md` | Human | Edit by hand. Keep current. |
| `docs/raw/` | Human supplies, LLM saves | Never modify after saving. One topic level only. |
| `docs/wiki/` | LLM | Do not hand-edit articles. Index and log update on every operation. |
| `app/` | Human + LLM | Application code. Stack and layout: see below. |

## Docs wiki workflow

- Method: [Astro-Han/karpathy-llm-wiki](https://github.com/Astro-Han/karpathy-llm-wiki), an Agent Skills-compatible skill.
- Install (run once, from the project root): `npx add-skill Astro-Han/karpathy-llm-wiki`
- The skill expects `raw/` and `wiki/` at the project root. Here they sit under `docs/`. Tell the agent at first ingest: "wiki root is `docs/`".
- Operations: Ingest (add a source), Query (ask), Lint (health check).
- Wiki is initialised by the first Ingest, which creates `index.md` and `log.md`.

## Diagram skill

- Source: [coleam00/excalidraw-diagram-skill](https://github.com/coleam00/excalidraw-diagram-skill), copied to `.claude/skills/excalidraw-diagram/`.
- Use: ask for a chart, graph or diagram. Output is a `.excalidraw` file. Save diagrams under `docs/`.
- Optional render check (PNG): `cd .claude/skills/excalidraw-diagram/references && uv sync && uv run playwright install chromium`
- Caution: the renderer loads modules from `esm.sh` on each render. Do not render sensitive content until that is reviewed.

## Stack convention

| Layer | Choice |
|---|---|
| Backend (BE) | Go |
| Frontend (FE) | React + Vite |
| Database (DB) | PostgreSQL |

## App layout

```
app/
├── backend/     Go module (entry: cmd/<name>/main.go)
├── frontend/    React + Vite
└── db/          Postgres migrations and seed data
```

- Backend entry: `app/backend/cmd/server/main.go`. Code in `app/backend/internal/wr/`.
- Migrations: plain SQL in `app/db/migrations/`, applied in name order at start.
- Agent skills: `skill/wreview-read/`, `skill/wreview-write/`, shared helper `skill/wr`, installer `skill/install.sh`.
- Commands: see `CLAUDE.md`.
