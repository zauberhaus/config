#!/bin/sh
# cspell:words govulncheck gosec securego
# Run go vet (suspicious constructs), govulncheck (known vulnerabilities), gosec (static security analysis)
# and gitleaks (hardcoded secrets in the working tree and git history).

# cspell:words zricethezav 

set -u

status=0

cd "$(dirname "$0")/.."

echo "==> go vet"
go vet ./... || status=1

echo "==> govulncheck"
go tool govulncheck ./... || status=1

echo "==> gosec"
go tool gosec ./... || status=1

echo "==> gitleaks (working tree)"
go tool gitleaks dir --no-banner --redact . || status=1

echo "==> gitleaks (git history)"
go tool gitleaks git --no-banner --redact . || status=1

if [ $status -ne 0 ]; then
  echo "FAILED!"
  exit 1
fi
echo "OK"
