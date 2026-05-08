#!/usr/bin/env bash

# Fail immediately if an error occurs
# Do not allow the use of undeclared variables
# Do not hide error in the pipeline
set -euo pipefail

# fabric
FABRIC_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
source "${FABRIC_ROOT}/scripts/env.sh"

info() {
  echo "INFO: $*"
}

warn() {
  echo "WARN: $*" >&2
}

fatal() {
  echo "ERROR: $*" >&2
  exit 1
}

detect_compose() {
  if docker compose version >/dev/null 2>&1; then
    echo "docker compose"
    return 0
  fi
  if command -v docker-compose >/dev/null 2>&1; then
    echo "docker-compose"
    return 0
  fi
  fatal "Docker Compose not found. Install Docker Compose v2 or docker-compose."
}

COMPOSE="$(detect_compose)"

usage() {
  echo "Usage: $0 {up|down|clean}"
}

check_command() {
  local cmd="$1"
  command -v "${cmd}" >/dev/null 2>&1 || fatal "Required command not found: ${cmd}"
}

check_up_prereqs() {
  check_command docker
  check_command fabric-ca-client
}

clear_fabric_containers() {
  local ids
  ids="$(docker ps -aq --filter label=service=hyperledger-fabric)"
  if [ -n "${ids}" ]; then
    info "Removing remaining Fabric containers"
    docker rm -f ${ids} >/dev/null 2>&1 || true
  fi
}

remove_chaincode_images() {
  local ids
  ids="$(docker images -aq --filter reference='dev-peer*')"
  if [ -n "${ids}" ]; then
    info "Removing generated chaincode images"
    docker image rm -f ${ids} >/dev/null 2>&1 || true
  fi
}

wait_for_ca_cert() {
  # /.../organizations/fabric-ca/importer/tls-cert.pem
  local cert="$1"
  # ca_importer
  local name="$2"
  for _ in {1..30}; do
    if [ -f "${cert}" ]; then
      return 0
    fi
    sleep 1
  done
  fatal "Timed out waiting for ${name} TLS certificate at ${cert}"
}

crypto_material_exists() {
  [ -d "${FABRIC_ROOT}/organizations/peerOrganizations" ] &&
    [ -d "${FABRIC_ROOT}/organizations/ordererOrganizations" ]
}

case "${1:-}" in
  up)
    check_up_prereqs
    info "Using compose command: ${COMPOSE}"
    info "Starting Fabric CA services"
    ${COMPOSE} -f "${FABRIC_ROOT}/compose/compose-ca.yaml" up -d
    wait_for_ca_cert "${FABRIC_ROOT}/organizations/fabric-ca/importer/tls-cert.pem" ca_importer
    wait_for_ca_cert "${FABRIC_ROOT}/organizations/fabric-ca/exporter/tls-cert.pem" ca_exporter
    wait_for_ca_cert "${FABRIC_ROOT}/organizations/fabric-ca/issuingbank/tls-cert.pem" ca_issuingbank
    wait_for_ca_cert "${FABRIC_ROOT}/organizations/fabric-ca/advisingbank/tls-cert.pem" ca_advisingbank
    wait_for_ca_cert "${FABRIC_ROOT}/organizations/fabric-ca/orderer/tls-cert.pem" ca_orderer
    if crypto_material_exists; then
      info "Using existing Fabric identity material"
    else
      info "Registering and enrolling Fabric identities"
      "${FABRIC_ROOT}/organizations/fabric-ca/registerEnroll.sh"
    fi
    info "Starting orderer and peer services"
    ${COMPOSE} -f "${FABRIC_ROOT}/compose/compose-net.yaml" up -d
    ;;
  down)
    info "Stopping Fabric network services"
    ${COMPOSE} -f "${FABRIC_ROOT}/compose/compose-net.yaml" down --volumes --remove-orphans
    ${COMPOSE} -f "${FABRIC_ROOT}/compose/compose-ca.yaml" down --volumes --remove-orphans
    ;;
  clean)
    info "Cleaning Fabric network services and generated artifacts"
    ${COMPOSE} -f "${FABRIC_ROOT}/compose/compose-net.yaml" down --volumes --remove-orphans || true
    ${COMPOSE} -f "${FABRIC_ROOT}/compose/compose-ca.yaml" down --volumes --remove-orphans || true
    clear_fabric_containers
    remove_chaincode_images
    rm -rf "${FABRIC_ROOT}/organizations/peerOrganizations" "${FABRIC_ROOT}/organizations/ordererOrganizations" "${FABRIC_ROOT}/channel-artifacts/"*
    find "${FABRIC_ROOT}/organizations/fabric-ca" -mindepth 2 -maxdepth 2 -type f ! -name .gitkeep ! -name registerEnroll.sh -delete
    find "${FABRIC_ROOT}/organizations/fabric-ca" -mindepth 2 -maxdepth 2 -type d -name msp -exec rm -rf {} +
    ;;
  *)
    usage
    exit 1
    ;;
esac
