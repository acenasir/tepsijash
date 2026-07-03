#!/usr/bin/env bash
# Generate the mutual-TLS material for remote worker nodes:
#   - a private CA
#   - a server cert per worker (dockerd --tlsverify)
#   - one client cert for the control plane
#
# Usage:
#   ./gen-docker-certs.sh init                # once: CA + client cert
#   ./gen-docker-certs.sh worker <name> <ip>  # per worker node
#
# Output lands in ./certs/. Copy certs/workers/<name>/ to the worker
# (see cloud-init/worker-node.yaml) and keep certs/{ca,cert,key}.pem next to
# the head-node compose file for the control plane to use.
set -euo pipefail

DIR="$(cd "$(dirname "$0")/.." && pwd)/certs"
DAYS=1825

init() {
  mkdir -p "$DIR"
  if [[ -f "$DIR/ca.pem" ]]; then
    echo "CA already exists at $DIR/ca.pem" >&2
    exit 1
  fi
  openssl genrsa -out "$DIR/ca-key.pem" 4096
  openssl req -new -x509 -days "$DAYS" -key "$DIR/ca-key.pem" -sha256 \
    -subj "/CN=tepsijash-docker-ca" -out "$DIR/ca.pem"

  # Client cert used by the control plane for every worker.
  openssl genrsa -out "$DIR/key.pem" 4096
  openssl req -new -key "$DIR/key.pem" -subj "/CN=tepsijash-control-plane" \
    -out "$DIR/client.csr"
  echo "extendedKeyUsage = clientAuth" > "$DIR/client-ext.cnf"
  openssl x509 -req -days "$DAYS" -sha256 -in "$DIR/client.csr" \
    -CA "$DIR/ca.pem" -CAkey "$DIR/ca-key.pem" -CAcreateserial \
    -extfile "$DIR/client-ext.cnf" -out "$DIR/cert.pem"
  rm "$DIR/client.csr" "$DIR/client-ext.cnf"
  chmod 0400 "$DIR"/*-key.pem "$DIR/key.pem"
  echo "CA and client cert written to $DIR"
}

worker() {
  local name="$1" ip="$2"
  local out="$DIR/workers/$name"
  mkdir -p "$out"
  openssl genrsa -out "$out/server-key.pem" 4096
  openssl req -new -key "$out/server-key.pem" -subj "/CN=$name" -out "$out/server.csr"
  cat > "$out/server-ext.cnf" <<EOF
subjectAltName = IP:$ip,IP:127.0.0.1
extendedKeyUsage = serverAuth
EOF
  openssl x509 -req -days "$DAYS" -sha256 -in "$out/server.csr" \
    -CA "$DIR/ca.pem" -CAkey "$DIR/ca-key.pem" -CAcreateserial \
    -extfile "$out/server-ext.cnf" -out "$out/server-cert.pem"
  cp "$DIR/ca.pem" "$out/ca.pem"
  rm "$out/server.csr" "$out/server-ext.cnf"
  chmod 0400 "$out/server-key.pem"
  echo "Worker certs written to $out — copy to the worker's /etc/docker/certs/"
}

case "${1:-}" in
  init)   init ;;
  worker) worker "${2:?worker name}" "${3:?worker ip}" ;;
  *)      echo "usage: $0 init | $0 worker <name> <ip>" >&2; exit 1 ;;
esac
