#!/usr/bin/env bash
set -euo pipefail

image=${1:-quiz-smoke:local}
admin=$(openssl rand -hex 24)
token=$(openssl rand -hex 32)

privileged() {
  if [ "$EUID" -eq 0 ]; then
    "$@"
  else
    sudo -n "$@"
  fi
}

QUIZ_ADMIN_PASSWORD="$admin" QUIZ_API_TOKEN="$token" QUIZ_BASE_URL=https://quiz.example.test \
  docker compose --env-file /dev/null -f docker-compose.example.yml config --format json \
  | jq -e --arg admin "$admin" --arg token "$token" '
      (.services | keys) == ["quiz"] and
      (.services.quiz | with_entries(select(.value != null)) | keys) == ["container_name","environment","image","mem_limit","networks","ports","restart","volumes"] and
      (.services.quiz.mem_limit | tostring) == "1073741824" and
      .services.quiz.image == "ghcr.io/daknoblo/quiz:latest" and
      .services.quiz.container_name == "quiz" and .services.quiz.restart == "unless-stopped" and
      .services.quiz.environment == {QUIZ_ADMIN_PASSWORD:$admin, QUIZ_API_TOKEN:$token, QUIZ_BASE_URL:"https://quiz.example.test"} and
      (.services.quiz.ports | map({host_ip,published,target})) == [{host_ip:"127.0.0.1",published:"8100",target:8080}] and
      (.services.quiz.volumes | map({type,source,target})) == [{type:"bind",source:(env.PWD + "/appdata"),target:"/appdata"}] and
      (.services.quiz.networks | keys) == ["docker_global"] and
      (.networks.docker_global | {name,external}) == {name:"docker_global",external:true}'
for missing in QUIZ_ADMIN_PASSWORD QUIZ_API_TOKEN QUIZ_BASE_URL; do
  if env QUIZ_ADMIN_PASSWORD="$admin" QUIZ_API_TOKEN="$token" QUIZ_BASE_URL=https://quiz.example.test \
    "$missing=" docker compose --env-file /dev/null -f docker-compose.example.yml config --quiet >/dev/null 2>&1; then
    echo "Compose accepted empty $missing" >&2
    exit 1
  fi
done

smoke() (
  storage=$1
  readonly=$2
  scratch=$(mktemp -d /tmp/quiz-smoke.XXXXXXXX)
  container=
  volume=
  sse_pid=
  # shellcheck disable=SC2329 # Called by the EXIT trap in this subshell.
  cleanup() {
    status=$?
    trap - EXIT
    if [ -n "$sse_pid" ] && kill -0 "$sse_pid" 2>/dev/null; then
      kill "$sse_pid" || status=1
      wait "$sse_pid" || [ "$?" -eq 143 ] || status=1
    fi
    if [ -n "$container" ]; then
      docker logs "$container" || status=1
      docker rm -f "$container" || status=1
    fi
    if [ -n "$volume" ]; then
      docker volume rm "$volume" || status=1
    fi
    privileged chown -R "$(id -u):$(id -g)" "$scratch" || status=1
    rm -r -- "$scratch" || status=1
    exit "$status"
  }
  trap cleanup EXIT

  case "$storage" in
    bind)
      mount="$scratch/appdata"
      if [ "$readonly" = true ]; then
        privileged mkdir -p "$mount/nested"
        printf 'existing root-owned file' > "$scratch/fixture"
        privileged cp "$scratch/fixture" "$mount/nested/file"
        privileged chown -R 0:0 "$mount"
      fi
      ;;
    named)
      volume=$(docker volume create)
      mount=$volume
      ;;
    *)
      echo "Unknown storage $storage" >&2
      exit 1
      ;;
  esac

  args=()
  if [ "$readonly" = true ]; then args+=(--read-only); fi
  container=$(docker run -d "${args[@]}" -p 127.0.0.1::8080 \
    -v "$mount:/appdata" -e QUIZ_ADMIN_PASSWORD="$admin" \
    -e QUIZ_API_TOKEN="$token" "$image")
  health() {
    url="http://$(docker port "$container" 8080/tcp)"
    curl -fsS --retry 30 --retry-connrefused --retry-all-errors --retry-delay 1 --retry-max-time 60 \
      "$url/healthz" | jq -e '.status == "ok"'
    docker exec "$container" /container-init -healthcheck
    docker top "$container" -eo pid,uid,gid,args | awk '
      NR == 2 { if ($2 != 65532 || $3 != 65532 || $4 != "/app/quiz" || NF != 4) exit 1 }
      END { if (NR != 2) exit 1 }'
  }
  stop() {
    start=$(date +%s%N)
    docker stop "$container"
    elapsed=$(( ($(date +%s%N) - start) / 1000000 ))
    echo "$storage read_only=$readonly: docker stop including SQLite close ${elapsed}ms"
    test "$elapsed" -lt 8000
    test "$(docker inspect -f '{{.State.ExitCode}}' "$container")" = 0
    docker logs "$container" | jq -es 'any(.[]; .msg == "database closed")'
  }
  health
  docker inspect "$container" | jq -e '
    .[0].Config.User == "0:0" and
    .[0].Config.Entrypoint == ["/container-init"] and
    .[0].Config.Healthcheck.Test == ["CMD","/container-init","-healthcheck"] and
    (.[0].HostConfig.Tmpfs // {} | length) == 0'
  if [ "$storage" = bind ]; then
    test "$(privileged stat -c '%u:%g:%a' "$mount")" = 65532:65532:700
  fi

  created=$(curl -fsS "$url/api/v1/quizzes" \
    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    -d '{"title":"Container smoke","pin":"0123"}')
  quiz=$(jq -er '.id' <<<"$created")
  short=$(jq -er '.short_id | select(test("^[2-9A-HJKMNP-TV-Z]{3}-[2-9A-HJKMNP-TV-Z]{3}$"))' <<<"$created")
  curl -fsS "$url/api/v1/quizzes/$quiz" -X PUT \
    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    -d '{"open":true}' | jq -e '.open'
  person=$(curl -fsS "$url/api/v1/quizzes/$quiz/persons" \
    -H "Authorization: Bearer $token" -H 'Content-Type: application/json' \
    -d '{"name":"Smoke person"}' | jq -er '.persons[0].id')
  printf '%s' 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAIAAACQd1PeAAAADElEQVR4nGP4z8AAAAMBAQDJ/pLvAAAAAElFTkSuQmCC' \
    | openssl base64 -d -A \
    | curl -fsS "$url/api/v1/quizzes/$quiz/images" \
      -H "Authorization: Bearer $token" -F "person_id=$person" \
      -F 'file=@-;filename=smoke.png;type=image/png' \
    | jq -e '.images | length == 1'
  docker cp "$container:/appdata/quiz.sqlite" "$scratch/quiz.sqlite"
  test "$(head -c 15 "$scratch/quiz.sqlite")" = "SQLite format 3"
  test "$(curl -sS "$url/public/join" -o /dev/null -w '%{http_code}' \
    -H "Origin: $url" -H 'Content-Type: application/json' -d "{\"id\":\"$short\",\"name\":\"Missing PIN\"}")" = 403
  test "$(curl -sS "$url/public/join" -o /dev/null -w '%{http_code}' \
    -H "Origin: $url" -H 'Content-Type: application/json' -d "{\"id\":\"$quiz\",\"name\":\"Internal ID\",\"pin\":\"0123\"}")" = 403
  test "$(curl -sS "$url/public/quizzes" -o /dev/null -w '%{http_code}')" = 404
  test "$(curl -sS "$url/public/quizzes/$quiz" -o /dev/null -w '%{http_code}')" = 404
  curl -fsS "$url/public/join" -c "$scratch/cookies" \
    -H "Origin: $url" -H 'Content-Type: application/json' -d "{\"id\":\"$short\",\"name\":\"SSE smoke\",\"pin\":\"0123\"}" \
    | jq -e --arg quiz "$quiz" '.saved and .quiz == $quiz'
  direct=$(curl -fsS "$url/q/$short")
  grep -q "value=\"$short\"" <<<"$direct"
  curl -fsS --no-buffer --max-time 20 -b "$scratch/cookies" \
    "$url/public/quizzes/$quiz/events" > "$scratch/events" &
  sse_pid=$!
  for _ in {1..100}; do
    if grep -q '^event: state' "$scratch/events"; then break; fi
    sleep 0.1
  done
  grep -q '^event: state' "$scratch/events"
  kill -0 "$sse_pid"
  stop
  wait "$sse_pid"
  sse_pid=
  if [ "$storage" = bind ] && [ "$readonly" = true ]; then
    privileged chown -R 0:0 "$mount"
  fi
  docker start "$container"
  health
  curl -fsS "$url/api/v1/quizzes/$quiz" -H "Authorization: Bearer $token" \
    | jq -e '.title == "Container smoke" and (.images | length == 1)'
  if [ "$storage" = bind ] && [ "$readonly" = true ]; then
    test "$(privileged cat "$mount/nested/file")" = "existing root-owned file"
    test "$(privileged stat -c '%u:%g:%a' "$mount/nested")" = 65532:65532:700
    test "$(privileged stat -c '%u:%g:%a' "$mount/nested/file")" = 65532:65532:600
  fi
  stop
)

nonroot() (
  writable=$1
  scratch=$(mktemp -d /tmp/quiz-smoke.XXXXXXXX)
  container=
  # shellcheck disable=SC2329 # Called by the EXIT trap in this subshell.
  cleanup() {
    status=$?
    trap - EXIT
    if [ -n "$container" ]; then
      docker logs "$container" || status=1
      docker rm -f "$container" || status=1
    fi
    privileged chown -R "$(id -u):$(id -g)" "$scratch" || status=1
    rm -r -- "$scratch" || status=1
    exit "$status"
  }
  trap cleanup EXIT
  mkdir "$scratch/appdata"
  chmod 0755 "$scratch/appdata"
  if [ "$writable" = true ]; then
    owner=12345:12345
  else
    owner=0:0
  fi
  privileged chown "$owner" "$scratch/appdata"
  container=$(docker run -d --read-only --user 12345:12345 -p 127.0.0.1::8080 \
    -v "$scratch/appdata:/appdata" -e QUIZ_ADMIN_PASSWORD="$admin" \
    -e QUIZ_API_TOKEN="$token" "$image")
  if [ "$writable" = true ]; then
    url="http://$(docker port "$container" 8080/tcp)"
    curl -fsS --retry 30 --retry-connrefused --retry-all-errors --retry-delay 1 --retry-max-time 60 \
      "$url/healthz" | jq -e '.status == "ok"'
    docker exec "$container" /container-init -healthcheck
    docker top "$container" -eo pid,uid,gid,args | awk '
      NR == 2 { if ($2 != 12345 || $3 != 12345 || $4 != "/app/quiz" || NF != 4) exit 1 }
      END { if (NR != 2) exit 1 }'
    docker stop "$container"
    test "$(docker inspect -f '{{.State.ExitCode}}' "$container")" = 0
  else
    test "$(timeout 20s docker wait "$container")" = 1
    docker logs "$container" 2>&1 | grep -F 'permission denied'
    test -z "$(privileged ls -A "$scratch/appdata")"
  fi
  test "$(privileged stat -c '%u:%g:%a' "$scratch/appdata")" = "$owner:755"
)

smoke bind false
smoke bind true
smoke named false
smoke named true
nonroot true
nonroot false
