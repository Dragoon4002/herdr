create table hosted_agents (
  agent_id       bigint primary key,
  image          text not null,
  price_per_hour numeric not null default 0,
  hirer_env_keys text[] not null default '{}',
  dev_env_enc    bytea,
  updated_at     timestamptz not null default now()
);

-- id = onchain Billing sessionId
create table sessions (
  id            bigint primary key,
  agent_id      bigint not null references hosted_agents (agent_id),
  hirer         text not null,
  status        text not null check (status in ('provisioning', 'running', 'stopping', 'closed', 'failed')),
  service_name  text not null,
  url           text,
  token_hash    text not null,
  peers         bigint[] not null default '{}',
  started_at    timestamptz,
  stopped_at    timestamptz,
  charged       numeric not null default 0,
  error         text,
  created_at    timestamptz not null default now()
);
create index sessions_hirer on sessions (lower(hirer));
create index sessions_live on sessions (status) where status in ('provisioning', 'running', 'stopping');

-- hirer env, deleted when the session closes
create table session_env (
  session_id    bigint primary key references sessions (id) on delete cascade,
  env_enc       bytea not null
);
