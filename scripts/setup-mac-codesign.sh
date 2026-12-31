#!/usr/bin/env bash
set -euo pipefail

# Creates a persistent self-signed macOS code signing certificate in the login
# keychain so local D-Alma.app builds keep a stable TCC designated requirement
# (Screen Recording, Accessibility, etc.) across rebuilds.
#
# Usage:
#   bash scripts/setup-mac-codesign.sh
#   bash scripts/setup-mac-codesign.sh "Custom Local Identity Name"

if [[ "$(uname)" != "Darwin" ]]; then
  echo "[setup-mac-codesign] This script only runs on macOS." >&2
  exit 1
fi

IDENTITY="${1:-${ALMA_MAC_SIGN_IDENTITY:-D-Alma Local Development}}"
KEYCHAIN="${HOME}/Library/Keychains/login.keychain-db"

if security find-identity -v -p codesigning "$KEYCHAIN" 2>/dev/null | grep -Fq "\"${IDENTITY}\""; then
  echo "[setup-mac-codesign] Valid code signing identity already exists: ${IDENTITY}"
  exit 0
fi

TMPDIR_WORK="$(mktemp -d)"
trap 'rm -rf "$TMPDIR_WORK"' EXIT

CERT_CFG="${TMPDIR_WORK}/cert.cnf"
KEY_PEM="${TMPDIR_WORK}/key.pem"
CERT_PEM="${TMPDIR_WORK}/cert.pem"
CERT_P12="${TMPDIR_WORK}/cert.p12"
P12_PASS="$(openssl rand -hex 16)"

cat > "$CERT_CFG" <<EOF
[req]
distinguished_name = dn
x509_extensions = v3_codesign
prompt = no

[dn]
CN = ${IDENTITY}

[v3_codesign]
basicConstraints = critical,CA:false
keyUsage = critical,digitalSignature
extendedKeyUsage = critical,codeSigning
EOF

echo "[setup-mac-codesign] Generating 10-year self-signed certificate: ${IDENTITY}"
openssl req -x509 -newkey rsa:2048 -nodes \
  -keyout "$KEY_PEM" \
  -out "$CERT_PEM" \
  -days 3650 \
  -config "$CERT_CFG"

# Use SHA-1/3DES PBE so macOS `security import` accepts PKCS#12 exported by OpenSSL 3+/4+
openssl pkcs12 -export \
  -keypbe PBE-SHA1-3DES \
  -certpbe PBE-SHA1-3DES \
  -macalg sha1 \
  -inkey "$KEY_PEM" \
  -in "$CERT_PEM" \
  -out "$CERT_P12" \
  -name "$IDENTITY" \
  -passout "pass:${P12_PASS}"

echo "[setup-mac-codesign] Importing into ${KEYCHAIN}..."
security import "$CERT_P12" -k "$KEYCHAIN" -P "$P12_PASS" -T /usr/bin/codesign

echo "[setup-mac-codesign] Trusting certificate for code signing (macOS may ask for your login password)..."
security add-trusted-cert -d -r trustRoot -p codeSign -k "$KEYCHAIN" "$CERT_PEM"

if security find-identity -v -p codesigning "$KEYCHAIN" 2>/dev/null | grep -Fq "\"${IDENTITY}\""; then
  echo "[setup-mac-codesign] Ready: ${IDENTITY}"
  echo "[setup-mac-codesign] Now run: pnpm build:lite"
else
  echo "[setup-mac-codesign] Imported, but not yet listed as valid by security find-identity -v -p codesigning." >&2
  echo "[setup-mac-codesign] Open Keychain Access, find \"${IDENTITY}\", and set Trust -> Code Signing to Always Trust." >&2
  exit 1
fi
