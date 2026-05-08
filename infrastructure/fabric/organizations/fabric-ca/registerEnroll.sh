#!/usr/bin/env bash

# Fail immediately if an error occurs
# Do not allow the use of undeclared variables
# Do not hide error in the pipeline
set -euo pipefail
# fabric
FABRIC_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
# fabric/organizations
export FABRIC_CA_CLIENT_HOME="${FABRIC_ROOT}/organizations"

write_node_ous() {
  # Get the first argument passed into the function
  # /.../organizations/peerOrganizations/importer.lc.com/msp
  # /.../organizations/ordererOrganizations/lc.com/msp
  local msp_dir="$1"
  # Declare local variable
  local ca_cert
  # Find CA certificate file in cacerts folder
  # localhost-7054-ca-importer.pem
  # localhost-11054-ca-orderer.pem
  ca_cert="$(basename "$(find "${msp_dir}/cacerts" -type f | head -n 1)")"

  cat > "${msp_dir}/config.yaml" <<EOF
  NodeOUs:
    Enable: true
    ClientOUIdentifier:
      Certificate: cacerts/${ca_cert}
      OrganizationalUnitIdentifier: client
    PeerOUIdentifier:
      Certificate: cacerts/${ca_cert}
      OrganizationalUnitIdentifier: peer
    AdminOUIdentifier:
      Certificate: cacerts/${ca_cert}
      OrganizationalUnitIdentifier: admin
    OrdererOUIdentifier:
      Certificate: cacerts/${ca_cert}
      OrganizationalUnitIdentifier: orderer
EOF
}

copy_peer_tls_material() {
  # /.../organizations/peerOrganizations/importer.lc.com/peers/peer0.importer.lc.com/tls
  local tls_dir="$1"
  cp "${tls_dir}/tlscacerts/"* "${tls_dir}/ca.crt"
  cp "${tls_dir}/signcerts/"* "${tls_dir}/server.crt"
  cp "${tls_dir}/keystore/"* "${tls_dir}/server.key"
}

copy_orderer_tls_material() {
  # /.../organizations/ordererOrganizations/lc.com/orderers/orderer1.lc.com/tls
  local tls_dir="$1"
  cp "${tls_dir}/tlscacerts/"* "${tls_dir}/ca.crt"
  cp "${tls_dir}/signcerts/"* "${tls_dir}/server.crt"
  cp "${tls_dir}/keystore/"* "${tls_dir}/server.key"
}

copy_client_tls_material() {
  # /.../organizations/ordererOrganizations/lc.com/users/Admin@lc.com/tls
  local tls_dir="$1"
  cp "${tls_dir}/tlscacerts/"* "${tls_dir}/ca.crt"
  cp "${tls_dir}/signcerts/"* "${tls_dir}/client.crt"
  cp "${tls_dir}/keystore/"* "${tls_dir}/client.key"
}

copy_peer_org_ca_material() {
  # /.../organizations/peerOrganizations/importer.lc.com
  local org_dir="$1"
  # importer.lc.com
  local domain="$2"
  # /.../organizations/fabric-ca/importer/ca-cert.pem
  local root_ca_cert="$3"

  mkdir -p "${org_dir}/msp/tlscacerts" "${org_dir}/tlsca" "${org_dir}/ca"
  cp "${root_ca_cert}" "${org_dir}/msp/tlscacerts/ca.crt"
  cp "${root_ca_cert}" "${org_dir}/tlsca/tlsca.${domain}-cert.pem"
  cp "${root_ca_cert}" "${org_dir}/ca/ca.${domain}-cert.pem"
}

copy_orderer_org_ca_material() {
  # /.../organizations/ordererOrganizations/lc.com
  local org_dir="$1"
  # lc.com
  local domain="$2"
  # /.../organizations/fabric-ca/orderer/ca-cert.pem
  local root_ca_cert="$3"

  mkdir -p "${org_dir}/msp/tlscacerts" "${org_dir}/tlsca"
  cp "${root_ca_cert}" "${org_dir}/msp/tlscacerts/tlsca.${domain}-cert.pem"
  cp "${root_ca_cert}" "${org_dir}/tlsca/tlsca.${domain}-cert.pem"
}

copy_orderer_msp_tls_ca() {
  # /.../organizations/ordererOrganizations/lc.com/orderers/orderer1.lc.com
  local orderer_dir="$1"
  # lc.com
  local domain="$2"

  mkdir -p "${orderer_dir}/msp/tlscacerts"
  cp "${orderer_dir}/tls/tlscacerts/"* "${orderer_dir}/msp/tlscacerts/tlsca.${domain}-cert.pem"
}

register_peer_org() {
  # importer
  local short="$1"
  # importer.lc.com
  local domain="$2"
  # ImporterOrgMSP
  local msp_id="$3"
  # ca-importer
  local ca_name="$4"
  # 7054
  local ca_port="$5"
  # importer
  local role="$6"

  # /.../organizations/peerOrganizations/importer.lc.com
  local org_dir="${FABRIC_ROOT}/organizations/peerOrganizations/${domain}"
  # /.../organizations/fabric-ca/importer/ca-cert.pem
  local root_ca_cert="${FABRIC_ROOT}/organizations/fabric-ca/${short}/ca-cert.pem"
  # https://localhost:7054
  local ca_url="https://localhost:${ca_port}"

  mkdir -p "${org_dir}"
  export FABRIC_CA_CLIENT_HOME="${org_dir}"

  fabric-ca-client enroll \
    -u "https://admin:adminpw@localhost:${ca_port}" \
    --caname "${ca_name}" \
    --tls.certfiles "${root_ca_cert}" \
    --mspdir "${org_dir}/msp"
  write_node_ous "${org_dir}/msp"
  copy_peer_org_ca_material "${org_dir}" "${domain}" "${root_ca_cert}"

  # Register peer
  fabric-ca-client register --caname "${ca_name}" --id.name "peer0" --id.secret "peer0pw" --id.type peer --tls.certfiles "${root_ca_cert}"
  # Register user
  fabric-ca-client register --caname "${ca_name}" --id.name "user1" --id.secret "user1pw" --id.type client --id.attrs "role=${role}:ecert" --tls.certfiles "${root_ca_cert}"
  # Register the org admin
  fabric-ca-client register --caname "${ca_name}" --id.name "${short}admin" --id.secret "${short}adminpw" --id.type admin --tls.certfiles "${root_ca_cert}"

  # Generate the peer0 msp
  fabric-ca-client enroll \
    -u "https://peer0:peer0pw@localhost:${ca_port}" \
    --caname "${ca_name}" \
    --tls.certfiles "${root_ca_cert}" \
    --mspdir "${org_dir}/peers/peer0.${domain}/msp"
  cp "${org_dir}/msp/config.yaml" "${org_dir}/peers/peer0.${domain}/msp/config.yaml"

  # Generate the peer0-tls certificates
  fabric-ca-client enroll \
    -u "https://peer0:peer0pw@localhost:${ca_port}" \
    --caname "${ca_name}" \
    --enrollment.profile tls \
    --csr.hosts "peer0.${domain}" \
    --csr.hosts localhost \
    --tls.certfiles "${root_ca_cert}" \
    --mspdir "${org_dir}/peers/peer0.${domain}/tls"
  copy_peer_tls_material "${org_dir}/peers/peer0.${domain}/tls"

  # Generate the user1 msp
  fabric-ca-client enroll \
    -u "https://user1:user1pw@localhost:${ca_port}" \
    --caname "${ca_name}" \
    --tls.certfiles "${root_ca_cert}" \
    --mspdir "${org_dir}/users/User1@${domain}/msp"
  cp "${org_dir}/msp/config.yaml" "${org_dir}/users/User1@${domain}/msp/config.yaml"

  # Generate the org admin msp
  fabric-ca-client enroll \
    -u "https://${short}admin:${short}adminpw@localhost:${ca_port}" \
    --caname "${ca_name}" \
    --tls.certfiles "${root_ca_cert}" \
    --mspdir "${org_dir}/users/Admin@${domain}/msp"
  cp "${org_dir}/msp/config.yaml" "${org_dir}/users/Admin@${domain}/msp/config.yaml"

  echo "Generated ${msp_id} MSP at ${org_dir}"
}

register_orderer_org() {
  local domain="lc.com"
  # /.../organizations/ordererOrganizations/lc.com
  local org_dir="${FABRIC_ROOT}/organizations/ordererOrganizations/${domain}"
  # /.../organizations/fabric-ca/orderer/ca-cert.pem
  local root_ca_cert="${FABRIC_ROOT}/organizations/fabric-ca/orderer/ca-cert.pem"
  local ca_port="11054"
  local ca_name="ca-orderer"

  mkdir -p "${org_dir}"
  export FABRIC_CA_CLIENT_HOME="${org_dir}"

  fabric-ca-client enroll \
    -u "https://admin:adminpw@localhost:${ca_port}" \
    --caname "${ca_name}" \
    --tls.certfiles "${root_ca_cert}" \
    --mspdir "${org_dir}/msp"
  write_node_ous "${org_dir}/msp"
  copy_orderer_org_ca_material "${org_dir}" "${domain}" "${root_ca_cert}"

  for node in orderer1 orderer2 orderer3; do
    # Register orderer
    fabric-ca-client register --caname "${ca_name}" --id.name "${node}" --id.secret "${node}pw" --id.type orderer --tls.certfiles "${root_ca_cert}"

    # Generate orderer msp
    fabric-ca-client enroll \
      -u "https://${node}:${node}pw@localhost:${ca_port}" \
      --caname "${ca_name}" \
      --tls.certfiles "${root_ca_cert}" \
      --mspdir "${org_dir}/orderers/${node}.${domain}/msp"
    cp "${org_dir}/msp/config.yaml" "${org_dir}/orderers/${node}.${domain}/msp/config.yaml"

    # Generate orderer-tls certificates
    fabric-ca-client enroll \
      -u "https://${node}:${node}pw@localhost:${ca_port}" \
      --caname "${ca_name}" \
      --enrollment.profile tls \
      --csr.hosts "${node}.${domain}" \
      --csr.hosts localhost \
      --tls.certfiles "${root_ca_cert}" \
      --mspdir "${org_dir}/orderers/${node}.${domain}/tls"
    copy_orderer_tls_material "${org_dir}/orderers/${node}.${domain}/tls"
    copy_orderer_msp_tls_ca "${org_dir}/orderers/${node}.${domain}" "${domain}"
  done

  # Register orderer admin
  fabric-ca-client register --caname "${ca_name}" --id.name ordereradmin --id.secret ordereradminpw --id.type admin --tls.certfiles "${root_ca_cert}"

  # Generate orderer admin msp
  fabric-ca-client enroll \
    -u "https://ordereradmin:ordereradminpw@localhost:${ca_port}" \
    --caname "${ca_name}" \
    --tls.certfiles "${root_ca_cert}" \
    --mspdir "${org_dir}/users/Admin@${domain}/msp"
  cp "${org_dir}/msp/config.yaml" "${org_dir}/users/Admin@${domain}/msp/config.yaml"

  # Generate orderer admin-tls certificates
  fabric-ca-client enroll \
    -u "https://ordereradmin:ordereradminpw@localhost:${ca_port}" \
    --caname "${ca_name}" \
    --enrollment.profile tls \
    --csr.hosts localhost \
    --tls.certfiles "${root_ca_cert}" \
    --mspdir "${org_dir}/users/Admin@${domain}/tls"
  copy_client_tls_material "${org_dir}/users/Admin@${domain}/tls"

  echo "Generated OrdererOrgMSP at ${org_dir}"
}

register_peer_org importer importer.lc.com ImporterOrgMSP ca-importer 7054 importer
register_peer_org exporter exporter.lc.com ExporterOrgMSP ca-exporter 8054 exporter
register_peer_org issuingbank issuingbank.lc.com IssuingBankOrgMSP ca-issuingbank 9054 bankOfficer
register_peer_org advisingbank advisingbank.lc.com AdvisingBankOrgMSP ca-advisingbank 10054 bankOfficer
register_orderer_org
