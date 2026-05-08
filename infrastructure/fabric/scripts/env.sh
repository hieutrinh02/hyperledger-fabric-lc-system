#!/usr/bin/env bash

# Fail immediately if an error occurs
# Do not allow the use of undeclared variables
# Do not hide error in the pipeline
set -euo pipefail

# fabric
FABRIC_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# hyperledger-fabric-lc-system
PROJECT_ROOT="$(cd "${FABRIC_ROOT}/../.." && pwd)"

# Load environment variables
if [ -f "${PROJECT_ROOT}/.env" ]; then
  set -a
  source "${PROJECT_ROOT}/.env"
  set +a
fi

# fabric
export FABRIC_ROOT
# hyperledger-fabric-lc-system
export PROJECT_ROOT
export PATH="${PROJECT_ROOT}/tools/bin:${FABRIC_ROOT}/bin:${PATH}"
# fabric/configtx
export FABRIC_CFG_PATH="${FABRIC_ROOT}/config"
# lcchannel
export CHANNEL_NAME="${CHANNEL_NAME:-lcchannel}"
# lc
export CHAINCODE_NAME="${CHAINCODE_NAME:-lc}"
# 1.0
export CHAINCODE_VERSION="${CHAINCODE_VERSION:-1.0}"
# 1
export CHAINCODE_SEQUENCE="${CHAINCODE_SEQUENCE:-1}"
# orderer1.lc.com
export ORDERER_HOSTNAME="${ORDERER_HOSTNAME:-orderer1.lc.com}"
# localhost:7050
export ORDERER_ADDRESS="${ORDERER_ADDRESS:-localhost:7050}"
# localhost:7053
export ORDERER_ADMIN_ADDRESS="${ORDERER_ADMIN_ADDRESS:-localhost:7053}"
# /.../organizations/ordererOrganizations/lc.com/orderers/orderer1.lc.com/tls/ca.crt
export ORDERER_CA="${FABRIC_ROOT}/organizations/ordererOrganizations/lc.com/orderers/${ORDERER_HOSTNAME}/tls/ca.crt"
# /.../organizations/ordererOrganizations/lc.com/users/Admin@lc.com/tls/client.crt
export ORDERER_ADMIN_TLS_SIGN_CERT="${FABRIC_ROOT}/organizations/ordererOrganizations/lc.com/users/Admin@lc.com/tls/client.crt"
# /.../organizations/ordererOrganizations/lc.com/users/Admin@lc.com/tls/client.key
export ORDERER_ADMIN_TLS_PRIVATE_KEY="${FABRIC_ROOT}/organizations/ordererOrganizations/lc.com/users/Admin@lc.com/tls/client.key"

orderer_host() {
  case "$1" in
    orderer1) echo "orderer1.lc.com" ;;
    orderer2) echo "orderer2.lc.com" ;;
    orderer3) echo "orderer3.lc.com" ;;
    *) echo "unknown orderer: $1" >&2; return 1 ;;
  esac
}

orderer_address() {
  case "$1" in
    orderer1) echo "localhost:7050" ;;
    orderer2) echo "localhost:8050" ;;
    orderer3) echo "localhost:9050" ;;
    *) echo "unknown orderer: $1" >&2; return 1 ;;
  esac
}

orderer_admin_address() {
  case "$1" in
    orderer1) echo "localhost:7053" ;;
    orderer2) echo "localhost:8053" ;;
    orderer3) echo "localhost:9053" ;;
    *) echo "unknown orderer: $1" >&2; return 1 ;;
  esac
}

orderer_ca() {
  local host
  host="$(orderer_host "$1")"
  echo "${FABRIC_ROOT}/organizations/ordererOrganizations/lc.com/orderers/${host}/tls/ca.crt"
}

peer_org_domain() {
  case "$1" in
    importer) echo "importer.lc.com" ;;
    exporter) echo "exporter.lc.com" ;;
    issuingbank) echo "issuingbank.lc.com" ;;
    advisingbank) echo "advisingbank.lc.com" ;;
    *) echo "unknown org: $1" >&2; return 1 ;;
  esac
}

peer_org_msp() {
  case "$1" in
    importer) echo "ImporterOrgMSP" ;;
    exporter) echo "ExporterOrgMSP" ;;
    issuingbank) echo "IssuingBankOrgMSP" ;;
    advisingbank) echo "AdvisingBankOrgMSP" ;;
    *) echo "unknown org: $1" >&2; return 1 ;;
  esac
}

peer_port() {
  case "$1" in
    importer) echo "7051" ;;
    exporter) echo "8051" ;;
    issuingbank) echo "9051" ;;
    advisingbank) echo "10051" ;;
    *) echo "unknown org: $1" >&2; return 1 ;;
  esac
}

set_peer_env() {
  # importer
  local org="$1"
  local domain msp port
  # importer.lc.com
  domain="$(peer_org_domain "${org}")"
  # ImporterOrgMSP
  msp="$(peer_org_msp "${org}")"
  # 7051
  port="$(peer_port "${org}")"

  export CORE_PEER_TLS_ENABLED=true
  export CORE_PEER_LOCALMSPID="${msp}"
  export CORE_PEER_ADDRESS="localhost:${port}"
  export CORE_PEER_TLS_ROOTCERT_FILE="${FABRIC_ROOT}/organizations/peerOrganizations/${domain}/peers/peer0.${domain}/tls/ca.crt"
  export CORE_PEER_MSPCONFIGPATH="${FABRIC_ROOT}/organizations/peerOrganizations/${domain}/users/Admin@${domain}/msp"
}
