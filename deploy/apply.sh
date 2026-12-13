#!/usr/bin/env bash
set -euo pipefail

release=$1
root=$2
export PUBLIC_DOMAIN=$3
env_file=$root/app.env

umask 077
exec 9>"$root/deploy.lock"
flock -w 120 9
if [[ ! -e $env_file ]]; then
    printf 'DB_PASSWORD=%s\nJWT_SECRET=%s\n' "$(openssl rand -hex 24)" "$(openssl rand -hex 32)" > "$env_file"
fi

compose() {
    local path=$1
    shift
    local release_name=${path##*/}
    local image_tag=${release_name%%.*}
    [[ "$image_tag" =~ ^[0-9a-f]{40}$ ]] || return 2
    IMAGE_TAG="$image_tag" docker compose --env-file "$env_file" --project-name go-finance --file "$path/compose.yaml" --file "$path/compose.prod.yaml" "$@"
}

if compose "$release" up -d --no-build --pull never --remove-orphans --wait --wait-timeout 150 &&
    curl -fsS --max-time 10 http://127.0.0.1:8080/ping | grep -Fxq pong; then
    ln -sfn "$release" "$root/current"
    compose "$release" ps
    exit 0
fi

compose "$release" ps -a >&2
compose "$release" logs --tail 60 >&2
if [[ -L $root/current ]]; then
    previous=$(readlink "$root/current")
    compose "$previous" up -d --no-build --pull never --remove-orphans --wait --wait-timeout 150
fi
exit 1
