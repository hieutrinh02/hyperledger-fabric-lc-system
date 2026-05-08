#!/usr/bin/env bash

# Fail immediately if an error occurs
# Do not allow the use of undeclared variables
# Do not hide error in the pipeline
set -euo pipefail

# fabric
FABRIC_ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# fabric/scripts/cc.sh
CC="${FABRIC_ROOT}/scripts/cc.sh"

"${CC}" importer invoke '{"function":"Mint","Args":["100000"]}' token
sleep 2
"${CC}" importer invoke '{"function":"CreateLC","Args":["LC001","78da6466ec0a712c82376d35e63e0d1452d8758f2794a9b8b1f51b0506a04379","100000"]}'
sleep 2
"${CC}" issuingbank invoke '{"function":"IssueLC","Args":["LC001"]}'
sleep 2
"${CC}" advisingbank invoke '{"function":"AdviseLC","Args":["LC001"]}'
sleep 2
"${CC}" exporter invoke '{"function":"ConfirmLC","Args":["LC001"]}'
sleep 2
"${CC}" exporter invoke '{"function":"SubmitDocuments","Args":["LC001","sha256:demo-documents"]}'
sleep 2
"${CC}" advisingbank invoke '{"function":"AdviseDocuments","Args":["LC001"]}'
sleep 2
"${CC}" issuingbank invoke '{"function":"AcceptDocuments","Args":["LC001"]}'
sleep 2
"${CC}" importer query '{"function":"GetLC","Args":["LC001"]}'
"${CC}" importer query '{"function":"BalanceOf","Args":["ImporterOrgMSP"]}' token
"${CC}" issuingbank query '{"function":"BalanceOf","Args":["IssuingBankOrgMSP"]}' token
"${CC}" exporter query '{"function":"BalanceOf","Args":["ExporterOrgMSP"]}' token
