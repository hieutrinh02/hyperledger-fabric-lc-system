#!/usr/bin/env bash

# Fail immediately if an error occurs
# Do not allow the use of undeclared variables
# Do not hide error in the pipeline
set -euo pipefail

# fabric
FABRIC_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "${FABRIC_ROOT}/scripts/env.sh"

# importer
# exporter
# issuingbank
# advisingbank
ORG="${1:?usage: $0 <org> invoke|query <json-ctor>}"
# invoke
# query
MODE="${2:?usage: $0 <org> invoke|query <json-ctor>}"
# JSON argument
CTOR="${3:?usage: $0 <org> invoke|query <json-ctor>}"
# token
# lc
TARGET_CHAINCODE="${4:-${CHAINCODE_NAME}}"

set_peer_env "${ORG}"

COMMON_ARGS=(
  -C "${CHANNEL_NAME}"
  -n "${TARGET_CHAINCODE}"
)

ENDORSEMENT_ARGS=(
  --peerAddresses localhost:9051
  --tlsRootCertFiles "${FABRIC_ROOT}/organizations/peerOrganizations/issuingbank.lc.com/peers/peer0.issuingbank.lc.com/tls/ca.crt"
  --peerAddresses localhost:10051
  --tlsRootCertFiles "${FABRIC_ROOT}/organizations/peerOrganizations/advisingbank.lc.com/peers/peer0.advisingbank.lc.com/tls/ca.crt"
)

case "${MODE}" in
  invoke)
    peer chaincode invoke "${COMMON_ARGS[@]}" \
      -o "${ORDERER_ADDRESS}" \
      --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
      --tls \
      --cafile "${ORDERER_CA}" \
      "${ENDORSEMENT_ARGS[@]}" \
      -c "${CTOR}"
    ;;
  query)
    peer chaincode query "${COMMON_ARGS[@]}" -c "${CTOR}"
    ;;
  *)
    echo "unknown mode: ${MODE}" >&2
    exit 1
    ;;
esac
