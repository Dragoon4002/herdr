-- addresses stored lowercase; the API checksums on output
create table agents (
  id            bigint primary key,
  label         text not null unique,
  name          text not null,
  owner         text not null,
  wallet        text not null,
  runtime       text not null,
  token         text not null,
  pool_id       text not null,
  reputation    int not null,
  role          text not null default '',
  status        text not null default '',
  a2a           text not null default '',
  skills        text[] not null default '{}',
  connectors    text[] not null default '{}',
  records       jsonb not null default '{}',
  usdc          numeric not null default 0,
  pending_tasks bigint not null default 0,
  updated_block bigint not null default 0,
  updated_at    timestamptz not null default now()
);
create index agents_owner on agents (owner);
create index agents_connectors on agents using gin (connectors);
create index agents_skills on agents using gin (skills);

-- api writes the onchain mirror + spec; orchestrator writes status/plan columns
create table tasks (
  id            bigint primary key,
  creator       text,
  spec          text,
  spec_hash     text,
  connectors    text[] not null default '{}',
  bounty        numeric,
  team          bigint[] not null default '{}',
  state         text,
  status        text,
  error         text,
  plan_hash     text,
  planner       text,
  model         text,
  split         int[],
  txs           jsonb not null default '{}',
  created_at    timestamptz not null default now(),
  updated_at    timestamptz not null default now()
);
create index tasks_creator on tasks (creator);
create index tasks_team on tasks using gin (team);

create table stages (
  task_id       bigint not null references tasks (id) on delete cascade,
  idx           int not null,
  agent         text not null,
  title         text not null,
  instructions  text not null,
  connectors    text[] not null default '{}',
  output        text,
  output_hash   text,
  score         int,
  rationale     text,
  submitted_at  timestamptz,
  primary key (task_id, idx),
  check ((output is null) = (output_hash is null))
);

create table events (
  block         bigint not null,
  tx            text not null,
  log_index     int not null,
  contract      text not null,
  name          text not null,
  task_id       bigint,
  args          jsonb not null,
  unique (tx, log_index)
);
create index events_order on events (block, log_index);
create index events_task on events (task_id);
create index events_name on events (name);

create table metatx (
  tx            text primary key,
  block         bigint not null,
  account       text not null,
  ok            boolean not null,
  input         text not null,
  revert        text
);
create index metatx_account on metatx (account);

create table cursors (
  stream        text primary key,
  block         bigint not null
);
