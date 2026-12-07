#!/usr/bin/env bash
set -euo pipefail

image=${1:-quiz-smoke:local}
admin=$(openssl rand -hex 24)
token=$(openssl rand -hex 32)

smoke() (
  volume=$(docker volume create)
  container=
  cleanup() {
    status=$?
    trap - EXIT
    if [ -n "$container" ]; then
      docker logs "$container" || status=1
      docker rm -f "$container" || status=1
    fi
    docker volume rm "$volume" || status=1
    exit "$status"
  }
  trap cleanup EXIT

  container=$(docker run -d "$@" -p 127.0.0.1::8080 \
    -v "$volume:/data" -e QUIZ_ADMIN_PASSWORD="$admin" \
    -e QUIZ_API_TOKEN="$token" "$image")
  health() {
    url="http://$(docker port "$container" 8080/tcp)"
    curl -fsS --retry 30 --retry-connrefused --retry-delay 1 --retry-max-time 60 \
      "$url/healthz" | jq -e '.status == "ok"'
    docker exec "$container" /app/quiz -healthcheck
  }
  health

  quiz=$(curl -fsS "$url/api/v1/quizzes" \
    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    -d '{"title":"Named volume smoke"}' | jq -er '.id')
  person=$(curl -fsS "$url/api/v1/quizzes/$quiz/persons" \
    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    -d '{"name":"Smoke person"}' | jq -er '.persons[0].id')
  printf '%s' 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC' \
    | openssl base64 -d -A \
    | curl -fsS "$url/api/v1/quizzes/$quiz/images" \
      -H "Authorization: Bearer $token" -F "person_id=$person" \
      -F 'file=@-;filename=smoke.png;type=image/png' \
    | jq -e '.images | length == 1'

  docker restart "$container"
  health
  curl -fsS "$url/api/v1/quizzes/$quiz" -H "Authorization: Bearer $token" \
    | jq -e '.title == "Named volume smoke" and (.images | length == 1)'
)

smoke --read-only
smoke
