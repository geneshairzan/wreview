# wreview skills

Two agent skills for [wreview](../README.md), the review gate for tasks, plans and RFCs.

| Skill | Use it to | Folder |
|---|---|---|
| `wreview-write` | Submit or revise a task, plan or RFC (Markdown) | [`wreview-write/`](wreview-write/SKILL.md) |
| `wreview-read` | Check status, decision and comments; look up an RFC by number | [`wreview-read/`](wreview-read/SKILL.md) |

Both call the same helper, [`wr`](wr), a small `bash` script over the wreview API.

## Install

Needs `bash`, `curl` and `jq`.

| Step | Action |
|---|---|
| 1 | Sign in to wreview, open **Settings**, create a token with **Write** access. It is shown once. |
| 2 | Clone this repo and keep it in place (the install uses links). |
| 3 | Run the installer with your URL and token. |

```bash
git clone https://github.com/geneshairzan/wreview.git
cd wreview
WREVIEW_URL=https://your-wreview-host WREVIEW_TOKEN=wr_... skill/install.sh
```

The installer does two things:

- Links both skills into `~/.claude/skills`, so every project on the machine can use them.
- Writes `~/.config/wreview/env` (mode 600) with the URL and token.

Run it again with new values to change the token. Run it without values to only refresh the links.

## Use

Ask the agent in plain words:

| You say | Skill used |
|---|---|
| "Submit this plan to wreview as an RFC in project demo." | `wreview-write` |
| "Check wreview for RFC 3." | `wreview-read` |
| "Revise the plan using the review comments, then resubmit." | both |

After a submit the agent gives you the review link and stops. It does not wait or poll.

## Commands

Run `wr` by full path, or put `skill/` on your `PATH`.

```bash
wr submit <project> <task_id> <file.md> [--kind task|rfc] [--rfc N] [--base N]
wr get    <project> <task_id>
wr rfc    <project> <rfc_no>
wr list   [--project P] [--status S] [--kind K] [--rfc N]
```

| Field | Rule |
|---|---|
| `project` | Slug `[a-z0-9-]`, created on first use. Reuse the exact slug. |
| `task_id` | Your stable id, unique per project. Same id means a new revision. |
| `--kind rfc` | A plan is an RFC. The server assigns the number. |
| `--rfc N` | On a task: reference RFC N in the same project. |
| `--base N` | Revision you read. A stale value returns 409. Default: latest. |

## Configuration

| Source | Used when |
|---|---|
| `WREVIEW_URL`, `WREVIEW_TOKEN` in the environment | Always first |
| `~/.config/wreview/env` | The variables are not set |
| `WREVIEW_CONFIG=/path/to/file` | You want a different config file |

## Update and remove

| Task | Command |
|---|---|
| Update | `git pull` in the clone. The links follow. |
| Remove | `rm ~/.claude/skills/wreview-read ~/.claude/skills/wreview-write ~/.config/wreview/env` |

## Security

- The token file is private (mode 600). Never commit it or paste it into a document.
- A token can read and submit. It cannot approve or reject; only a signed-in person can.
- For a machine that only reads, create a read-only token. The write skill then fails with 403 by design.
- Do not submit employee personal data, secrets or credentials in the Markdown.

## Troubleshooting

| Symptom | Cause and fix |
|---|---|
| `set WREVIEW_URL` | No config. Run `install.sh` with the variables set. |
| `HTTP 401` | Token wrong, expired or revoked. Create a new one in Settings. |
| `HTTP 403` | Read-only token, or a token limited to another project. |
| `HTTP 409` | Someone changed the document. Run `wr get`, merge, submit again. |
| `jq: command not found` | Install `jq`. |

Other agents: link or copy the two skill folders into that agent's skills folder, or call `wr` directly.
