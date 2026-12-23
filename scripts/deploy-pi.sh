#!/usr/bin/env bash
# Release to the production Pi: test, cross-compile, back up database and binaries, apply new migrations, restart, verify.
set -euo pipefail
cd "$(dirname "$0")/.."
target="${1:-pi}"
[[ "$(ssh "$target" hostname)" == songyy-pi ]]
[[ -z "$(git status --porcelain)" ]] || { echo 'A clean checkout is required'; exit 1; }
git fetch -q origin main
[[ "$(git rev-parse HEAD)" == "$(git rev-parse origin/main)" ]] || { echo 'HEAD must be origin/main'; exit 1; }
go test ./...
build="$(mktemp -d)"
trap 'rm -rf "$build"' EXIT
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o "$build/integ-feedback" ./cmd/server
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o "$build/integ-feedback-export" ./cmd/feedback-export
cp -R migrations "$build/migrations"
remote="$(ssh "$target" 'mktemp -d /tmp/integ-feedback-release.XXXXXX')"
scp -qr "$build/." "$target:$remote/"
ssh "$target" sudo -n sh -s "$remote" <<'REMOTE'
set -eu
release=$1
trap 'rm -rf "$release"' EXIT
db() { sudo -u postgres psql -v ON_ERROR_STOP=1 -qAt -d integ_feedback "$@"; }
backup=/var/backups/integ-feedback/$(date +%Y%m%d-%H%M%S)
umask 077
mkdir -p "$backup"
sudo -u postgres pg_dump -Fc integ_feedback > "$backup/integ_feedback.dump"
test -s "$backup/integ_feedback.dump"
cp -p /usr/local/bin/integ-feedback /usr/local/bin/integ-feedback-export "$backup/"
for file in "$release"/migrations/*.sql; do
  name=$(basename "$file")
  [ -z "$(db -c "SELECT 1 FROM schema_migrations WHERE name='$name'")" ] || continue
  # The tables belong to the service's role, so new objects must too.
  { echo 'SET ROLE integ_feedback; BEGIN;'; cat "$file"; echo "INSERT INTO schema_migrations(name) VALUES ('$name'); COMMIT;"; } | db
  echo "migrated $name"
done
install -m 0755 "$release/integ-feedback" /usr/local/bin/integ-feedback
install -m 0755 "$release/integ-feedback-export" /usr/local/bin/integ-feedback-export
rollback="sudo install -m 0755 $backup/integ-feedback $backup/integ-feedback-export /usr/local/bin/ && sudo systemctl restart integ-feedback"
systemctl restart integ-feedback
curl --retry 10 --retry-connrefused --retry-delay 1 -fsS http://127.0.0.1:8385/version || { echo; echo "FAILED, roll back: $rollback"; exit 1; }
echo
echo "roll back: $rollback"
REMOTE
