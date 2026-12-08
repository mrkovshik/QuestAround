#!/bin/sh
# Ручной бэкап «прямо сейчас»: база + фото в deploy/backups.
# Скачать к себе:  scp root@IP:/opt/questaround/deploy/backups/* .
set -eu
cd "$(dirname "$0")"
mkdir -p backups
ts=$(date +%Y%m%d-%H%M)
for db in questaround questaround_rs; do
  docker compose exec -T postgres pg_dump -U questaround "$db" | gzip > "backups/$db-$ts.sql.gz"
done
docker compose run --rm --no-deps -T --entrypoint tar app czf - -C /data media > "backups/media-$ts.tar.gz"
docker compose run --rm --no-deps -T --entrypoint tar app-rs czf - -C /data media > "backups/media_rs-$ts.tar.gz"
ls -lh backups | tail -5
