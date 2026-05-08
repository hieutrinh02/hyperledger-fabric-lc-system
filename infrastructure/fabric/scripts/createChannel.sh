#!/usr/bin/env bash

# Fail immediately if an error occurs
# Do not allow the use of undeclared variables
# Do not hide error in the pipeline
set -euo pipefail

# fabric
FABRIC_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "${FABRIC_ROOT}/scripts/env.sh"

# fabric/channel-artifacts/lcchannel.block
CHANNEL_BLOCK="${FABRIC_ROOT}/channel-artifacts/${CHANNEL_NAME}.block"

# Create channel genesis block
(
  cd "${FABRIC_ROOT}"
  FABRIC_CFG_PATH="${FABRIC_ROOT}/configtx" configtxgen \
    -profile LCChannelUsingRaft \
    -channelID "${CHANNEL_NAME}" \
    -outputBlock "${CHANNEL_BLOCK}"
)

# Join orderer to the channel
for orderer in orderer1 orderer2 orderer3; do
  osnadmin channel join \
    --channelID "${CHANNEL_NAME}" \
    --config-block "${CHANNEL_BLOCK}" \
    -o "$(orderer_admin_address "${orderer}")" \
    --ca-file "$(orderer_ca "${orderer}")" \
    --client-cert "${ORDERER_ADMIN_TLS_SIGN_CERT}" \
    --client-key "${ORDERER_ADMIN_TLS_PRIVATE_KEY}"
done

sleep 2

# Fetch channel genesis block from orderer
set_peer_env importer
peer channel fetch 0 "${FABRIC_ROOT}/channel-artifacts/${CHANNEL_NAME}_genesis.block" \
  -o "${ORDERER_ADDRESS}" \
  --ordererTLSHostnameOverride "${ORDERER_HOSTNAME}" \
  -c "${CHANNEL_NAME}" \
  --tls \
  --cafile "${ORDERER_CA}"

# Join peer to the channel
for org in importer exporter issuingbank advisingbank; do
  set_peer_env "${org}"
  peer channel join -b "${FABRIC_ROOT}/channel-artifacts/${CHANNEL_NAME}_genesis.block"
done

# Set anchor peer
for org in importer exporter issuingbank advisingbank; do
  "${FABRIC_ROOT}/scripts/setAnchorPeer.sh" "${org}"
done

echo "Channel ${CHANNEL_NAME} created and joined by all peers."
