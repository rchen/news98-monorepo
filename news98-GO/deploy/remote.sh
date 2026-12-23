#!/usr/bin/env bash
# 在正式主機上以 root 執行（由 deploy.sh 透過 `ssh … sudo bash -s` 送過去，不需要事先放到主機上）。
#
#   remote.sh install <version>   安裝 /tmp/news98-admin-<version>，切換 current、重啟、健康檢查；失敗退回上一版
#   remote.sh rollback            退回上一版
#
# 目錄：/opt/news98-admin/releases/<version>/news98-admin，/opt/news98-admin/current 指向使用中的版本，
# previous 指向上一版（rollback 時兩者對調，再 rollback 一次就回到原本的版本）。
set -euo pipefail

root=/opt/news98-admin
releases=$root/releases
current=$root/current
previous=$root/previous
service=news98-admin
keep=5

# healthy 等服務回應 /admin/api/healthz（最多 30 秒）。
healthy() {
  local addr
  addr=$(sed -n 's/^ADDR=//p' /etc/news98-admin/env | tail -n 1)
  for _ in $(seq 30); do
    if ADDR=${addr:-:8080} "$current/news98-admin" healthcheck >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  return 1
}

# link <symlink> <目標>：原子地更新 symlink。
link() {
  ln -sfn "$2" "$1.tmp"
  mv -T "$1.tmp" "$1"
}

# switch_to 把 current 指到 <release 目錄> 並重啟服務。
switch_to() {
  link "$current" "$1"
  systemctl restart "$service"
}

case ${1:-} in
install)
  version=${2:?version}
  src=/tmp/news98-admin-$version
  dir=$releases/$version
  prev=$(readlink -f "$current" 2>/dev/null || true)

  mkdir -p "$dir"
  install -m 755 "$src" "$dir/news98-admin"
  rm -f "$src"
  touch "$dir"

  echo "==> 切換到 $version"
  switch_to "$dir"
  if healthy; then
    echo "==> $version 已啟動"
  else
    echo "!! $version 健康檢查失敗，最近的日誌：" >&2
    journalctl -u "$service" -n 30 --no-pager >&2 || true
    if [[ -n $prev && $prev != "$dir" ]]; then
      echo "!! 退回 $(basename "$prev")" >&2
      switch_to "$prev"
      rm -rf "$dir"
      healthy || echo "!! 上一版也沒有通過健康檢查" >&2
    fi
    exit 1
  fi

  if [[ -n $prev && $prev != "$dir" ]]; then
    link "$previous" "$prev"
  fi

  # 只保留最近的 $keep 版（current、previous 指向的不刪）
  keep_cur=$(readlink -f "$current")
  keep_prev=$(readlink -f "$previous" 2>/dev/null || true)
  ls -1dt "$releases"/*/ | sed 's#/$##' | tail -n +$((keep + 1)) \
    | { grep -vxF -e "$keep_cur" -e "${keep_prev:-$keep_cur}" || true; } | xargs -r rm -rf
  ;;
rollback)
  prev=$(readlink -f "$previous" 2>/dev/null || true)
  if [[ -z $prev || ! -x $prev/news98-admin ]]; then
    echo "沒有可以退回的版本" >&2
    exit 1
  fi
  now=$(readlink -f "$current")
  echo "==> 退回 $(basename "$prev")（目前 $(basename "$now")）"
  switch_to "$prev"
  link "$previous" "$now"
  healthy || { echo "!! 健康檢查失敗" >&2; exit 1; }
  ;;
*)
  echo "usage: remote.sh install <version> | rollback" >&2
  exit 2
  ;;
esac
