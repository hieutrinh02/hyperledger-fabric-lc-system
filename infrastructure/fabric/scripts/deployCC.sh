#!/usr/bin/env bash

# Fail immediately if an error occurs
# Do not allow the use of undeclared variables
# Do not hide error in the pipeline
set -euo pipefail

# fabric
FABRIC_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "${FABRIC_ROOT}/scripts/env.sh"

CC_POLICY="AND('IssuingBankOrgMSP.peer','AdvisingBankOrgMSP.peer')"
ENDORSEMENT_ARGS=(
  --peerAddresses localhost:7051
  --tlsRootCertFiles "${FABRIC_ROOT}/organizations/peerOrganizations/importer.lc.com/peers/peer0.importer.lc.com/tls/ca.crt"
  --peerAddresses localhost:8051
  --tlsRootCertFiles "${FABRIC_ROOT}/organizations/peerOrganizations/exporter.lc.com/peers/peer0.exporter.lc.com/tls/ca.crt"
  --peerAddresses localhost:9051
  --tlsRootCertFiles "${FABRIC_ROOT}/organizations/peerOrganizations/issuingbank.lc.com/peers/peer0.issuingbank.lc.com/tls/ca.crt"
  --peerAddresses localhost:10051
  --tlsRootCertFiles "${FABRIC_ROOT}/organizations/peerOrganizations/advisingbank.lc.com/peers/peer0.advisingbank.lc.com/tls/ca.crt"
)

deploy_chaincode() {
  # token
  # lc
  local name="$1"
  # hyperledger-fabric-lc-system/chaincode/token
  # hyperledger-fabric-lc-system/chaincode/lc
  local src_path="$2"
  # 1.0
  local version="$3"
  # 1
  local sequence="$4"
  # fabric/channel-artifacts/token.tar.gz
  # fabric/channel-artifacts/lc.tar.gz
  local package_path="${FABRIC_ROOT}/channel-artifacts/${name}.tar.gz"
  # token_1.0
  # lc_1.0
  local label="${name}_${version}"
  local package_id

  # Package chaincode
  peer lifecycle chaincode package "${package_path}" \
    --path "${src_path}" \
    --lang golang \
    --label "${label}"

  # Install chaincode on peer
  for org in importer exporter issuingbank advisingbank; do
    set_peer_env "${org}"
    peer lifecycle chaincode install "${package_path}"
  done

  # Calculate package id
  package_id="$(peer lifecycle chaincode calculatepackageid "${package_path}")"

  # Approve the definition
  for org in importer exporter issuingbank advisingbank; do
    set_peer_env "${org}"
    peer lifecycle chaincode approveformyorg \
      -o "${ORDERER_ADDRESS}" \
      --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
      --channelID "${CHANNEL_NAME}" \
      --name "${name}" \
      --version "${version}" \
      --package-id "${package_id}" \
      --sequence "${sequence}" \
      --signature-policy "${CC_POLICY}" \
      --tls \
      --cafile "${ORDERER_CA}"
  done

  # Check commit readiness of the chaincode definition
  set_peer_env importer
  peer lifecycle chaincode checkcommitreadiness \
    --channelID "${CHANNEL_NAME}" \
    --name "${name}" \
    --version "${version}" \
    --sequence "${sequence}" \
    --signature-policy "${CC_POLICY}" \
    --output json

  # Commit the definition
  peer lifecycle chaincode commit \
    -o "${ORDERER_ADDRESS}" \
    --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
    --channelID "${CHANNEL_NAME}" \
    --name "${name}" \
    --version "${version}" \
    --sequence "${sequence}" \
    --signature-policy "${CC_POLICY}" \
    --tls \
    --cafile "${ORDERER_CA}" \
    "${ENDORSEMENT_ARGS[@]}"

  # Query chaincode definition
  peer lifecycle chaincode querycommitted \
    --channelID "${CHANNEL_NAME}" \
    --name "${name}"
}

deploy_chaincode "token" "${PROJECT_ROOT}/chaincode/token" "${CHAINCODE_VERSION}" "${CHAINCODE_SEQUENCE}"
deploy_chaincode "${CHAINCODE_NAME}" "${PROJECT_ROOT}/chaincode/lc" "${CHAINCODE_VERSION}" "${CHAINCODE_SEQUENCE}"
