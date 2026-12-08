#!/usr/bin/env bash
#
# 后端开发启动脚本（由 apps/server/Taskfile.yml 的 dev 任务调用）。
#
# 开关原样透传（Taskfile 的 CLI_ARGS）：
#
#   --db=pg|mysql|sqlite  换库（pg/mysql 会先拉起本端 docker-compose 的容器）
#   --once                单次运行，不监听变更（不需要 air）
#   --down                只停掉拉起的容器，不启动服务
#
# 工作目录必须是 apps/server（go.mod、.air.toml、configs/、docker-compose.yml 都在这里）。

set -euf

cd "$(dirname "${BASH_SOURCE[0]}")/.."

AIR_VERSION=v1.67.4
CONFIG_FILE=configs/config.yaml
COMPOSE_FILE=docker-compose.yml

db=sqlite
once=false
down=false
for arg in "$@"; do
  case "$arg" in
    --db=pg | --db=postgres) db=pg ;;
    --db=mysql) db=mysql ;;
    --db=sqlite) db=sqlite ;;
    --db=*)
      # 本端认的开关，值写错就别偷偷退回默认库：静默换库比报错更难查。
      printf '✗ --db 只支持 pg / mysql / sqlite，收到：%s\n' "$arg" >&2
      exit 1
      ;;
    --once) once=true ;;
    --down) down=true ;;
  esac
done

# 先把容器的事办完：--down 只停容器，不启动服务。
if [ "$down" = true ]; then
  docker compose -f "$COMPOSE_FILE" down
  exit 0
fi

config="$CONFIG_FILE"
case "$db" in
  pg)
    config=configs/config.postgres.yaml
    docker compose -f "$COMPOSE_FILE" up -d --wait postgres redis
    ;;
  mysql)
    config=configs/config.mysql.yaml
    docker compose -f "$COMPOSE_FILE" up -d --wait mysql redis
    ;;
esac

mkdir -p data

# --once：跑一次就退，不监听变更，也不需要 air。
if [ "$once" = true ]; then
  exec go run ./cmd/server -config "$config"
fi

if ! command -v air >/dev/null 2>&1; then
  printf '✗ 未找到 air：先执行 go install github.com/air-verse/air@%s\n' "$AIR_VERSION" >&2
  exit 1
fi
exec air -c .air.toml -- -config "$config"
