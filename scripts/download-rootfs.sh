#!/usr/bin/env bash
set -euo pipefail

VERSION="3.23.4"
ARCH="x86_64"
EXPECTED_SHA256="85498865362aa7ebececa0d725a2f2e4db7ac4e4b2850b8df21645afa0d03ee3"

BASE_URL="https://dl-cdn.alpinelinux.org/alpine/latest-stable/releases/${ARCH}"
TARBALL="alpine-minirootfs-${VERSION}-${ARCH}.tar.gz"
RESOURCES_DIR="resources"
ROOTFS_DIR="${RESOURCES_DIR}/rootfs/${ARCH}"
TARBALL_PATH="${RESOURCES_DIR}/${TARBALL}"

mkdir -p "${RESOURCES_DIR}" "${ROOTFS_DIR}"

if [[ ! -f "${TARBALL_PATH}" ]]; then
  curl -fL "${BASE_URL}/${TARBALL}" -o "${TARBALL_PATH}"
fi

actual_sha256="$(sha256sum "${TARBALL_PATH}" | awk '{print $1}')"
if [[ "${actual_sha256}" != "${EXPECTED_SHA256}" ]]; then
  echo "sha256 mismatch for ${TARBALL_PATH}" >&2
  echo "expected: ${EXPECTED_SHA256}" >&2
  echo "actual:   ${actual_sha256}" >&2
  exit 1
fi

rm -rf "${ROOTFS_DIR}"
mkdir -p "${ROOTFS_DIR}"
tar -xzf "${TARBALL_PATH}" -C "${ROOTFS_DIR}"

echo "Downloaded ${TARBALL_PATH} and extracted to ${ROOTFS_DIR}"

cat > ${ROOTFS_DIR}/etc/resolv.conf <<EOF
# public dns for now
nameserver 1.1.1.1
options edns0 trust-ad
search .
EOF

echo "Injected resolv.conf at ${ROOTFS_DIR}/etc/resolve.conf"
