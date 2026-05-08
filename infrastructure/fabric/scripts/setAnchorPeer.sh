#!/usr/bin/env bash

# Fail immediately if an error occurs
# Do not allow the use of undeclared variables
# Do not hide error in the pipeline
set -euo pipefail

# fabric
FABRIC_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "${FABRIC_ROOT}/scripts/env.sh"

# importer
ORG="${1:?usage: $0 <org>}"
# importer.lc.com
DOMAIN="$(peer_org_domain "${ORG}")"
# ImporterOrgMSP
MSP_ID="$(peer_org_msp "${ORG}")"
# 7051
PORT="$(peer_port "${ORG}")"
# peer0.importer.lc.com
HOST="peer0.${DOMAIN}"
# /.../channel-artifacts/anchor-${ORG}
WORK_DIR="${FABRIC_ROOT}/channel-artifacts/anchor-${ORG}"

set_peer_env "${ORG}"
rm -rf "${WORK_DIR}"
mkdir -p "${WORK_DIR}"

# Fetch the most recent configuration block for the channel
peer channel fetch config "${WORK_DIR}/config_block.pb" \
  -o "${ORDERER_ADDRESS}" \
  --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
  -c "${CHANNEL_NAME}" \
  --tls \
  --cafile "${ORDERER_CA}"

# Decode config block to JSON
configtxlator proto_decode \
  --input "${WORK_DIR}/config_block.pb" \
  --type common.Block \
  --output "${WORK_DIR}/config_block.json"

# Isolate config
jq '.data.data[0].payload.data.config' \
  "${WORK_DIR}/config_block.json" > "${WORK_DIR}/config.json"

# Modify the configuration to append the anchor peer
jq '.channel_group.groups.Application.groups."'${MSP_ID}'".values += {
  "AnchorPeers": {
    "mod_policy": "Admins",
    "value": {
      "anchor_peers": [
        {
          "host": "'${HOST}'",
          "port": '${PORT}'
        }
      ]
    },
    "version": "0"
  }
}' "${WORK_DIR}/config.json" > "${WORK_DIR}/modified_config.json"

# 
configtxlator proto_encode \
  --input "${WORK_DIR}/config.json" \
  --type common.Config \
  --output "${WORK_DIR}/config.pb"

configtxlator proto_encode \
  --input "${WORK_DIR}/modified_config.json" \
  --type common.Config \
  --output "${WORK_DIR}/modified_config.pb"

configtxlator compute_update \
  --channel_id "${CHANNEL_NAME}" \
  --original "${WORK_DIR}/config.pb" \
  --updated "${WORK_DIR}/modified_config.pb" \
  --output "${WORK_DIR}/anchor_update.pb"

configtxlator proto_decode \
  --input "${WORK_DIR}/anchor_update.pb" \
  --type common.ConfigUpdate \
  --output "${WORK_DIR}/anchor_update.json"

echo '{"payload":{"header":{"channel_header":{"channel_id":"'${CHANNEL_NAME}'", "type":2}},"data":{"config_update":'$(cat "${WORK_DIR}/anchor_update.json")'}}}' \
  | jq . > "${WORK_DIR}/anchor_update_in_envelope.json"

configtxlator proto_encode \
  --input "${WORK_DIR}/anchor_update_in_envelope.json" \
  --type common.Envelope \
  --output "${WORK_DIR}/anchor_update_in_envelope.pb"

# Update anchor peer
peer channel update \
  -f "${WORK_DIR}/anchor_update_in_envelope.pb" \
  -c "${CHANNEL_NAME}" \
  -o "${ORDERER_ADDRESS}" \
  --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
  --tls \
  --cafile "${ORDERER_CA}"

echo "Set anchor peer for ${MSP_ID}: ${HOST}:${PORT}"
