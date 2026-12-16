#!/usr/bin/env bash
source "$(dirname "${BASH_SOURCE[0]}")/_lib.sh"

if migration_output="$(run_migrate up 2>&1)"; then
  printf '%s\n' "$migration_output"
  exit 0
else
  migration_status=$?
fi
printf '%s\n' "$migration_output" >&2

# The async Hamyar migration reached develop after higher versions were deployed.
# Repair only this known missing version, then resume the normal strict upgrade.
hamyar_version=20261207170000
if ! grep -Eq 'goose run: error: found 1 missing migrations before current version [0-9]+:$' <<< "$migration_output" ||
   ! grep -Eq "^[[:space:]]+version $hamyar_version: .*/${hamyar_version}_async_trip_suggestions_and_notification\.sql$" <<< "$migration_output"; then
  exit "$migration_status"
fi

printf 'Applying missing Hamyar migration %s before resuming the upgrade.\n' "$hamyar_version"
run_migrate -allow-missing up-to "$hamyar_version"
run_migrate up
