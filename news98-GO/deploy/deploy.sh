#!/usr/bin/env bash
# 部署 Go 後台到正式主機（doc/deploy.md）。
#
#   deploy/deploy.sh <ssh 主機>              建置 Linux 執行檔、上傳、切換版本、重啟、健康檢查（失敗自動退回上一版）
#   deploy/deploy.sh <ssh 主機> --rollback   退回上一版
#
# 環境變數：DEPLOY_ARCH（預設 amd64）。主機上的帳號需要免密碼 sudo。
set -euo pipefail

cd "$(dirname "$0")/.."

if [[ $# -lt 1 ]]; then
  sed -n '2,7p' "$0" | sed 's/^# \{0,1\}//'
  exit 2
fi
host=$1
action=${2:-deploy}

if [[ $action == --rollback ]]; then
  ssh "$host" "sudo bash -s -- rollback" < deploy/remote.sh
  exit
fi
if [[ $action != deploy ]]; then
  echo "unknown option: $action" >&2
  exit 2
fi

arch=${DEPLOY_ARCH:-amd64}
version=$(git describe --tags --always --dirty 2>/dev/null || echo dev)
if [[ $version == *-dirty ]]; then
  echo "工作目錄有未 commit 的變更（$version），請先 commit 再部署" >&2
  exit 1
fi

make build-linux DEPLOY_ARCH="$arch" VERSION="$version"
bin="bin/news98-admin-linux-$arch"

echo "==> 上傳 $version 到 $host"
scp -q "$bin" "$host:/tmp/news98-admin-$version"
ssh "$host" "sudo bash -s -- install $version" < deploy/remote.sh
