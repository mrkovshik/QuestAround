#!/bin/sh
# Обновление до последней версии из GitHub: забрать код, пересобрать, перезапустить.
# Игры не прерываются надолго: состояние в базе, клиенты переподключатся сами.
#
# Запуск вручную:          /opt/questaround/deploy/update.sh [force]
# Запуск из GitHub Actions: по SSH-ключу с command="…/update.sh" в authorized_keys;
#   аргументы приходят в SSH_ORIGINAL_COMMAND: "deploy <sha> [force]".
#
# Если идёт игра, обновление откладывается (код выхода 75) — чтобы не дёргать
# игроков посреди уровня. «force» — обновить всё равно.
set -eu
cd "$(dirname "$0")"

SHA=""
FORCE=""
# shellcheck disable=SC2086
for arg in ${SSH_ORIGINAL_COMMAND:-} "$@"; do
  case "$arg" in
    deploy) ;;
    force) FORCE=1 ;;
    *)
      if printf '%s' "$arg" | grep -Eq '^[0-9a-f]{40}$'; then
        SHA="$arg"
      else
        echo "неизвестный аргумент: $arg" >&2
        exit 2
      fi
      ;;
  esac
done

# Не единственный ли это запуск (два пуша подряд).
exec 9>/tmp/questaround-update.lock
if ! flock -n 9; then
  echo "Обновление уже идёт — ждём его." >&2
  flock 9
fi

if [ -z "$FORCE" ]; then
  # Спрашиваем у обеих установок список игр (токен ведущего — в окружении контейнера).
  runs=""
  for svc in app app-rs; do
    runs="$runs$(docker compose exec -T "$svc" sh -c \
      'wget -qO- --header "Authorization: Bearer $QUESTAROUND_ADMIN_TOKEN" http://127.0.0.1:8080/admin/v1/runs' \
      2>/dev/null || true)"
  done
  if printf '%s' "$runs" | grep -q '"status":"running"'; then
    echo "Сейчас идёт игра — обновление отложено, чтобы не перезапускать сервер посреди уровня." >&2
    echo "Обновить всё равно: $0 force  (или Actions → Deploy → Run workflow с force)." >&2
    exit 75
  fi
fi

git fetch --quiet origin main
if [ -n "$SHA" ]; then
  git merge --ff-only --quiet "$SHA"
else
  git merge --ff-only --quiet origin/main
fi
echo "Версия: $(git log -1 --format='%h %s')"

# База сербской установки: создаём при первом запуске (Postgres создаёт сам только первую).
docker compose up -d postgres
for _ in $(seq 1 30); do
  docker compose exec -T postgres pg_isready -U questaround -q && break
  sleep 2
done
if ! docker compose exec -T postgres psql -U questaround -d postgres -tAc \
  "SELECT 1 FROM pg_database WHERE datname = 'questaround_rs'" | grep -q 1; then
  docker compose exec -T postgres createdb -U questaround questaround_rs
  echo "Создана база questaround_rs (Сербия)."
fi

docker compose up -d --build
docker image prune -f >/dev/null

# Ждём, пока обе установки ответят.
ok=""
for _ in $(seq 1 30); do
  ok=1
  for svc in app app-rs; do
    docker compose exec -T "$svc" wget -qO- http://127.0.0.1:8080/healthz >/dev/null 2>&1 || ok=""
  done
  if [ -n "$ok" ]; then
    docker compose ps
    echo "Готово."
    exit 0
  fi
  sleep 2
done
docker compose ps
docker compose logs --tail=30 app app-rs
echo "Приложение не ответило за минуту — смотрите логи выше." >&2
exit 1
