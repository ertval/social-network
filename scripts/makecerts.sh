#!/usr/bin/env bash

# Load variables from .env
set -a
source .env
set +a

CERT_FILE="${TLS_CERT_FILE:-${SERVER_TLS_CERT_FILE:-certs/server.crt}}"
KEY_FILE="${TLS_KEY_FILE:-${SERVER_TLS_KEY_FILE:-certs/server.key}}"
HOST_NAME="${HOST:-${SERVER_HOST:-localhost}}"

if [ -f "$CERT_FILE" ] && [ -f "$KEY_FILE" ]; then
  echo "Certs already exist, skipping"
  exit 0
fi

mkdir -p certs
openssl req -x509 \
  -newkey rsa:4096 \
  -sha256 \
  -nodes \
  -keyout "$KEY_FILE" \
  -out "$CERT_FILE" \
  -days 825 -subj "/CN=${HOST_NAME}" \
  -addext "subjectAltName=DNS:${HOST_NAME},DNS:forum"
echo "Certificate generated successfully."
