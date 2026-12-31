#!/bin/sh
# Load workload for the M0 ticket 03 memory measurement: print 5010 colored,
# wide-character (Chinese/Japanese/emoji) lines into the PTY, then hold the
# terminal open so the process can be measured with footprint/ps.
#
# Usage: KART_PROTO_SHELL="$PWD/scripts/terminal-load.sh" ./build/proto-terminal
i=0
while [ "$i" -lt 5010 ]; do
  printf '\033[38;5;46mline-%04d\033[0m 中文数据 こんにちは 😀\n' "$i"
  i=$((i + 1))
done
sleep 30
