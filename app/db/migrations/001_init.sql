-- wreview schema. Ids are text (uuid string) to keep scanning trivial.

create table users (
  id text primary key default gen_random_uuid()::text,
  sentra_id text not null unique,
  email text not null default '',
  name text not null default '',
  last_login_at timestamptz not null default now()
);

-- id is sha256 of the cookie value; the raw value is never stored.
create table sessions (
  id text primary key,
  user_id text not null references users(id) on delete cascade,
  expires_at timestamptz not null,
  created_at timestamptz not null default now()
);

create table projects (
  id text primary key default gen_random_uuid()::text,
  slug text not null unique,
  rfc_seq int not null default 0,
  created_at timestamptz not null default now()
);

-- hash is sha256 of the token; the raw token is shown once. project_slug null = all projects.
create table api_tokens (
  id text primary key default gen_random_uuid()::text,
  name text not null,
  hash text not null unique,
  can_write boolean not null default false,
  project_slug text,
  created_by text references users(id) on delete set null,
  expires_at timestamptz,
  revoked_at timestamptz,
  last_used_at timestamptz,
  created_at timestamptz not null default now()
);

-- kind task|rfc (plan = rfc). rfc_no: allocated for kind rfc, a reference for kind task.
create table documents (
  id text primary key default gen_random_uuid()::text,
  project_id text not null references projects(id),
  task_id text not null,
  kind text not null check (kind in ('task', 'rfc')),
  rfc_no int,
  status text not null default 'submitted' check (status in ('submitted', 'changes_requested', 'approved', 'rejected')),
  current_rev int not null default 1,
  approved_rev int,
  created_at timestamptz not null default now(),
  updated_at timestamptz not null default now(),
  unique (project_id, task_id)
);
create unique index documents_rfc_no on documents (project_id, rfc_no) where kind = 'rfc';
create index documents_rfc_ref on documents (project_id, rfc_no);
create index documents_status on documents (status, updated_at desc);

-- Immutable: one full body per revision.
create table revisions (
  document_id text not null references documents(id) on delete cascade,
  rev int not null,
  content text not null,
  author text not null,
  created_at timestamptz not null default now(),
  primary key (document_id, rev)
);

create table decisions (
  id bigserial primary key,
  document_id text not null references documents(id) on delete cascade,
  rev int not null,
  status text not null check (status in ('approved', 'rejected', 'changes_requested')),
  reason text not null default '',
  reviewer_id text references users(id) on delete set null,
  created_at timestamptz not null default now()
);
create index decisions_doc on decisions (document_id, id);

create table comments (
  id bigserial primary key,
  document_id text not null references documents(id) on delete cascade,
  rev int not null,
  body text not null,
  author_id text references users(id) on delete set null,
  resolved boolean not null default false,
  created_at timestamptz not null default now()
);
create index comments_doc on comments (document_id, id);

create table idempotency (
  token_id text not null,
  key text not null,
  status int not null,
  body jsonb not null,
  created_at timestamptz not null default now(),
  primary key (token_id, key)
);

create table audit (
  id bigserial primary key,
  at timestamptz not null default now(),
  actor text not null,
  action text not null,
  target text not null default '',
  detail jsonb
);
