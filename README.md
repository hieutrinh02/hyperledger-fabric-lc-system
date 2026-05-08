<h1 align="center">Hyperledger Fabric LC System</h1>

<p align="center">
  <a href="LICENSE">
    <img src="https://img.shields.io/badge/License-MIT-green" />
  </a>
  <img src="https://img.shields.io/badge/status-educational-blue" />
  <img src="https://img.shields.io/badge/version-v0.1.0-blue" />
  <img src="https://img.shields.io/badge/Hyperledger-Fabric-2F3136" />
  <img src="https://img.shields.io/badge/Chaincode-Go-00ADD8" />
  <img src="https://img.shields.io/badge/Backend-Go-00ADD8" />
  <img src="https://img.shields.io/badge/Frontend-Vite-646CFF" />
  <img src="https://img.shields.io/badge/Metrics-Prometheus-E6522C" />
  <img src="https://img.shields.io/badge/Dashboard-Grafana-F46800" />
</p>

<p align="center">
  <img src="assets/frontend.png" width="800">
</p>

## ✨ Overview

This repository contains a Letter of Credit (LC) system built on Hyperledger Fabric.

The goal of this project is to explore:

- Multi-organization Fabric network design
- Fabric CA based identity bootstrapping
- Three-node Raft ordering service
- Go chaincode for LC workflow state transitions
- Chaincode-to-chaincode settlement using a minimal token chaincode
- Fabric Gateway integration from a Go backend
- A React UI for driving the LC lifecycle
- Prometheus and Grafana monitoring for Fabric peer/orderer metrics

The focus of this project is building Fabric system from the infrastructure layer upward while keeping the business flow concrete enough to demonstrate a real trade-finance workflow.

## 📄 High-level system design

<p align="center">
  <img src="assets/high-level-system-design.png" alt="High-level system design" width="500">
</p>

### Design highlights

- **Four participant orgs**: importer, exporter, issuing bank, and advising bank each have one peer.
- **Raft ordering service**: three orderers run under `OrdererOrgMSP`.
- **Channel**: all peers and orderers participate in `lcchannel`.
- **Fabric CA identities**: MSP material is generated through CA registration and enrollment.
- **Chaincode**: `lc` manages the LC workflow and calls `token` for settlement transfers.
- **Application layer**: the Go backend uses Fabric Gateway, while the Vite React frontend drives the user workflow.
- **Observability**: Prometheus scrapes Fabric metrics and Grafana renders the provisioned dashboard.

## 🚀 Features

- **Network bootstrap**
  - Starts Fabric CA services, peers, and orderers.
  - Generates organization MSP material from Fabric CA.
  - Creates the `lcchannel` application channel.
  - Joins all peers and all three orderers to the channel.

- **LC chaincode**
  - Creates an LC request with terms.
  - Enforces role-based business authorization with client MSP checks.
  - Rejects skipped or out-of-order state transitions.
  - Calls the token chaincode to fund and settle the LC.

- **Settlement token chaincode**
  - Mints demo settlement tokens for the importer.
  - Transfers funds from importer to issuing bank when an LC is created.
  - Transfers funds from issuing bank to exporter when documents are accepted.
  - Tracks balances and total supply.

- **Go backend**
  - Uses Fabric Gateway to submit and evaluate transactions.
  - Maps each UI actor to the matching Fabric identity.
  - Exposes HTTP API for workflow operations.
  - Uses a lightweight signed token for local demo authentication.

- **React frontend**
  - Supports login as importer, exporter, issuing bank, or advising bank.
  - Shows the current LC status and workflow progress.
  - Displays settlement token balances.
  - Enables the next valid action for the logged-in actor.

- **Monitoring**
  - Scrapes Fabric peer and orderer `/metrics` endpoints with Prometheus.
  - Provisions Grafana datasource and dashboard from files.
  - Tracks node health, block height, Raft leader status, broadcast activity, and endorsement activity.

## 🔐 Chaincode authorization

The deployed chaincodes use this chaincode-level endorsement policy:

```text
AND('IssuingBankOrgMSP.peer','AdvisingBankOrgMSP.peer')
```

Business authorization is still enforced inside the LC chaincode through the client MSP:

| Function | Allowed client MSP |
| --- | --- |
| `CreateLC` | `ImporterOrgMSP` |
| `IssueLC` | `IssuingBankOrgMSP` |
| `AdviseLC` | `AdvisingBankOrgMSP` |
| `ConfirmLC` | `ExporterOrgMSP` |
| `SubmitDocuments` | `ExporterOrgMSP` |
| `AdviseDocuments` | `AdvisingBankOrgMSP` |
| `AcceptDocuments` | `IssuingBankOrgMSP` |
| `RejectDocuments` | `AdvisingBankOrgMSP` at `DOCUMENTS_SUBMITTED`, `IssuingBankOrgMSP` at `DOCUMENTS_ADVISED` |
| `GetLC`, `GetAllLCs` | all four participant orgs |

## 🔁 LC state machine

```text
REQUESTED
  -> ISSUED
  -> ADVISED
  -> CONFIRMED
  -> DOCUMENTS_SUBMITTED
  -> DOCUMENTS_ADVISED
  -> PAID

DOCUMENTS_SUBMITTED
  -> REJECTED

DOCUMENTS_ADVISED
  -> REJECTED
```

The chaincode rejects invalid transitions.

`CreateLC` captures the public LC terms:

```text
id, goodsDescriptionHash, amount
```

`goodsDescriptionHash` stores a hash of the goods description instead of raw goods text. The system uses fixed organization accounts: `ImporterOrgMSP`, `ExporterOrgMSP`, `IssuingBankOrgMSP`, and `AdvisingBankOrgMSP`.

## 🪙 Settlement token

The `token` chaincode models a fungible settlement token for the LC demo:

```text
Mint(amount)
Transfer(to, amount, reference)
BalanceOf(account)
TotalSupply()
```

`Mint` is restricted to `ImporterOrgMSP` and credits the importer account.

During `CreateLC`, the `lc` chaincode calls `token` on the same channel to transfer the LC amount from `ImporterOrgMSP` to `IssuingBankOrgMSP`. During `AcceptDocuments`, `lc` calls `token` again to transfer the LC amount from `IssuingBankOrgMSP` to `ExporterOrgMSP`, records `PAY-<LC_ID>` as the payment reference, and marks the LC as `PAID`.

## 📊 Monitoring

<p align="center">
  <img src="assets/grafana-fabric-overview.png" width="800">
</p>

Prometheus and Grafana are included as a Fabric-focused monitoring stack.

| Service | Container | URL | Notes |
| --- | --- | --- | --- |
| Prometheus | `prometheus.lc.com` | `http://localhost:9090` | Scrapes Fabric `/metrics` endpoints |
| Grafana | `grafana.lc.com` | `http://localhost:3001` | Login `admin` / `admin` |

Dashboard URL:

```text
http://localhost:3001/d/fabric-overview/fabric-overview
```

## 🧰 Tech Stack

- Blockchain framework: Hyperledger Fabric
- Fabric peer/orderer: `2.5.15`
- Fabric CA: `1.5.17`
- Ordering: Raft
- Chaincode language: Go
- Backend: Go, Fabric Gateway
- Frontend: React 19, Vite 7, TypeScript
- Monitoring: Prometheus `v2.55.1`, Grafana `11.3.1`
- Container runtime: Docker Compose

## 🧪 Chaincode Tests

The Go chaincode packages include tests for the LC workflow, role checks, state transitions, token minting, transfers, and invalid input paths.

Run all chaincode tests:

```bash
cd chaincode/lc && go test ./...
cd ../token && go test ./...
```

## 🛠 Build & Run

Prerequisites:

- Docker and Docker Compose
- Go
- Node.js and npm
- Fabric Docker images and Fabric binaries available in `./tools/bin`.
  See the official [Hyperledger Fabric install guide](https://hyperledger-fabric.readthedocs.io/en/release-2.5/install.html) for downloading Fabric Docker images and CLI binaries.
  - `peer`
  - `configtxgen`
  - `configtxlator`
  - `osnadmin`
  - `fabric-ca-client`

Copy `.env.example` to `.env`

Start the Fabric network:

```bash
make fabric-up
```

Create the channel:

```bash
make channel-create
```

Deploy the `lc` and `token` chaincodes:

```bash
make cc-deploy
```

Run the scripted LC demo:

```bash
make demo
```

Start the backend API:

```bash
make api
```

Start the frontend:

```bash
make web
```

Start monitoring:

```bash
make monitoring-up
```

Stop services:

```bash
make monitoring-down
make fabric-down
```

Clean generated identities, channel artifacts:

```bash
make fabric-clean
```

## 🌐 Local Services

| Service | URL |
| --- | --- |
| API | `http://localhost:8080` |
| Web UI | Vite local URL printed by `make web`, usually `http://localhost:5173` |
| Prometheus | `http://localhost:9090` |
| Grafana | `http://localhost:3001` |

Demo UI accounts:

| Actor | Password |
| --- | --- |
| `importer` | `importerpw` |
| `exporter` | `exporterpw` |
| `issuingbank` | `issuingbankpw` |
| `advisingbank` | `advisingbankpw` |

## 🔌 API Endpoints

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/health` | API health check |
| `POST` | `/auth/login` | Login as one demo actor |
| `GET` | `/lc?id=<ID>` | Query one LC |
| `GET` | `/lcs` | Query all LCs visible to the actor |
| `GET` | `/balances` | Query settlement token balances |
| `POST` | `/token/mint` | Mint demo settlement tokens as importer |
| `POST` | `/lc/create` | Create and fund an LC |
| `POST` | `/lc/issue` | Issue the LC as issuing bank |
| `POST` | `/lc/advise` | Advise the LC as advising bank |
| `POST` | `/lc/confirm` | Confirm the LC as exporter |
| `POST` | `/lc/submit-documents` | Submit document hash as exporter |
| `POST` | `/lc/advise-documents` | Advise documents as advising bank |
| `POST` | `/lc/accept-documents` | Accept documents and settle payment as issuing bank |
| `POST` | `/lc/reject-documents` | Reject documents at the allowed review stage |

## ⚠️ Disclaimer

This code is for educational purposes only, has not been audited, and is provided without any warranties or guarantees.

## 📜 License

This project is licensed under the MIT License.
