#!/bin/bash
# Compila la API para la EC2 (Linux ARM64, t4g) en ./sigema-api.
set -euo pipefail
cd "$(dirname "$0")/../.."
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags='-s -w' -o sigema-api ./cmd/api
shasum -a 256 sigema-api
