#!/usr/bin/env bash
# Builds DriveX. If drive-client.env exists (never committed), its Google
# Drive OAuth client is embedded so users can connect Drive without
# creating their own client_id.
set -euo pipefail
cd "$(dirname "$0")/.."

ldflags=""
if [[ -f drive-client.env ]]; then
  # Parsed, not sourced: only these two keys are read.
  id=$(sed -n 's/^DRIVEX_DRIVE_CLIENT_ID=//p' drive-client.env | tr -d '"'"'"' \r')
  secret=$(sed -n 's/^DRIVEX_DRIVE_CLIENT_SECRET=//p' drive-client.env | tr -d '"'"'"' \r')
  if [[ -z "$id" || -z "$secret" ]]; then
    echo "drive-client.env: faltan DRIVEX_DRIVE_CLIENT_ID o DRIVEX_DRIVE_CLIENT_SECRET" >&2
    exit 1
  fi
  ldflags="-X main.defaultDriveClientID=$id -X main.defaultDriveClientSecret=$secret"
  echo "Incluyendo client_id de Google Drive: ${id:0:12}…"
else
  echo "Sin drive-client.env: Google Drive pedirá client_id propio."
fi

exec wails build -tags webkit2_41 -ldflags "$ldflags" "$@"
