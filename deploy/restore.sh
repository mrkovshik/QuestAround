#!/bin/sh
# Восстановление базы из дампа:
#   ./restore.sh backups/questaround-YYYYMMDD-HHMM.sql.gz      — Россия
#   ./restore.sh backups/questaround_rs-YYYYMMDD-HHMM.sql.gz   — Сербия
# База определяется по имени файла. ВНИМАНИЕ: текущие данные в ней будут заменены.
set -eu
cd "$(dirname "$0")"
dump=${1:?укажите файл дампа}
case "$(basename "$dump")" in
  questaround_rs-*) db=questaround_rs svc=app-rs ;;
  questaround-*) db=questaround svc=app ;;
  *) echo "не понял по имени файла, чья это база (questaround-… или questaround_rs-…)" >&2; exit 2 ;;
esac
printf 'Заменить базу %s данными из %s? Введите yes: ' "$db" "$dump"
read -r ok
[ "$ok" = "yes" ] || { echo "отменено"; exit 1; }
docker compose stop "$svc"
docker compose exec -T postgres psql -U questaround -d postgres -c "DROP DATABASE IF EXISTS $db" -c "CREATE DATABASE $db OWNER questaround"
gunzip -c "$dump" | docker compose exec -T postgres psql -q -U questaround -d "$db"
docker compose start "$svc"
echo "готово"
