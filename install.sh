#!/bin/sh
set -eu
cd "$(dirname "$0")"
case "${1:-}" in
  ""|--prepare) ;;
  *) echo '用法：./install.sh [--prepare]' >&2; exit 2 ;;
esac
command -v python3 >/dev/null || { echo '需要 Python 3.9+' >&2; exit 1; }
command -v go >/dev/null || { echo '需要 Go 1.23+' >&2; exit 1; }
./xiaoya-ai doctor
./build.sh
./xiaoya-ai install
if [ "${1:-}" = --prepare ] || [ ! -t 0 ]; then
  echo '程序已安装。请在本地终端运行 ./xiaoya-ai setup 输入密钥并启动。'
  exit 0
fi
./xiaoya-ai setup
