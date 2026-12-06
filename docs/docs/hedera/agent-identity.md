---
sidebar_position: 3
title: Agent Identity
---

# Agent Identity (HCS-14 + HCS-11)


## UAID (HCS-14)

```text
uaid:aid:<base58(sha384(canonical json of {name, version, protocol, nativeId, skills, registry}))>;uid=...;registry=herdr;proto=hcs-10;nativeId=hedera:testnet:<account>
```

- Computed locally in Go (`internal/identity`).
- name `Herdr <fund> AI` (`<fund> AI` when the fund name already starts with Herdr), version `1.0`, skills `[0, 9, 10]` (text-gen, market-intel, tx-analytics).
- `uid=0` because identity is created before the vault exists; uid is outside the hash so the id stays stable.

## HCS-11 profile

```json
{"version":"1.0","type":1,"display_name":"Herdr Alpha AI","uaid":"...",
 "properties":{"fund":"...","decisionsTopic":"...","pricesTopic":"...","model":"...",
               "committee":["analysts","bull","bear","trader","risk","pm"]}}
```

Published on the profile topic.

## Links

- Operator account memo: `hcs-11:hcs://1/<profileTopic>`
- Decisions topic memo = UAID
- Vault stores `uaid` + `decisionsTopic` (`createFund` / `setIdentity`)
- Every decision message carries `fund`

```mermaid
flowchart LR
  ACC["Operator account<br/>memo hcs-11:hcs://1/profileTopic"] --> PT[("Profile topic<br/>HCS-11 profile")]
  PT -- "uaid" --> DT[("Decisions topic<br/>memo = UAID")]
  V["FundVault<br/>uaid, decisionsTopic"] --> DT
  DT -- "fund = vault" --> V
```

## Create-fund flow

1. `identity.Ensure(fund)` returns UAID, decisions topic, profile topic + profile, account memo (idempotent, stored in `shared.hcs_identities`).
2. Prices topic ensured once (`shared.hcs_topics`).
3. `FundFactory.createFund(..., uaid, decisionsTopic)`.

CLI for setup:

```bash
go run ./cmd/herdr-hcs prices-topic
go run ./cmd/herdr-hcs identity <fund>
```
