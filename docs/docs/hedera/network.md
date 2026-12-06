---
sidebar_position: 1
title: Network
---

# Hedera Network (testnet only)


| | Value |
|---|---|
| Chain id | 296 |
| JSON-RPC | `https://testnet.hashio.io/api` (desk prefers env `HEDERA_TESTNET_RPC`) |
| Mirror node | `https://testnet.mirrornode.hedera.com` |
| Explorer | `https://hashscan.io/testnet` |
| Operator | one ECDSA key, env `HEDERA_TESTNET_OPERATOR_KEY` (never logged); account id looked up via mirror `GET /api/v1/accounts/{evm}` |

```mermaid
flowchart LR
  subgraph clients
    GO["Desk (go-ethereum ethclient)"]
    MM["Invest (MetaMask, EIP-1193)"]
    HCSC["Desk HCS (hiero-sdk-go)"]
  end
  GO -- "JSON-RPC" --> RPC["Hashio testnet RPC"]
  MM -- "JSON-RPC" --> RPC
  HCSC -- "topic submit" --> HN["Hedera consensus"]
  GO -- "REST" --> MN["Mirror node"]
  MM -- "REST" --> MN
  RPC --> HN
  HN --> MN
```

Contracts are called via JSON-RPC (go-ethereum ABI in the desk, MetaMask in Invest). HCS uses `hiero-sdk-go` (`internal/hcs`). Reads use mirror REST.
