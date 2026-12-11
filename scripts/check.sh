#!/usr/bin/env bash
# 检查（wt land 合入前跑它）：只含能在 Linux 上跑的检查。
# Windows 上的 go test 与实机验收见 AGENTS.md。
# 用法：bash scripts/check.sh
set -euo pipefail
cd "$(dirname "$0")/.."

STATICCHECK="honnef.co/go/tools/cmd/staticcheck@v0.8.2"

if grep -q '^toolchain' go.mod; then
  echo "check: go.mod 不应有 toolchain 行，版本只由 go 行固定" >&2
  exit 1
fi
want="go$(sed -n 's/^go \([0-9][0-9.]*\)$/\1/p' go.mod)"
have="$(go env GOVERSION 2>/dev/null || true)"
if [ "$have" != "$want" ]; then
  echo "check: Go 工具链是 ${have:-（没有 go）}，与 go.mod 的 $want 不符" >&2
  exit 1
fi

GO_ROOT="$(go env GOROOT)"
GO="$GO_ROOT/bin/go"
GOFMT="$GO_ROOT/bin/gofmt"

unformatted="$("$GOFMT" -l .)"
if [ -n "$unformatted" ]; then
  echo "check: 以下 Go 文件需运行 gofmt：" >&2
  echo "$unformatted" >&2
  exit 1
fi

STATICCHECK_GOPROXY="file://$("$GO" env GOMODCACHE)/cache/download,$("$GO" env GOPROXY)"
"$GO" vet ./...
GOOS=windows GOARCH=amd64 "$GO" vet ./...
GOPROXY="$STATICCHECK_GOPROXY" "$GO" run "$STATICCHECK" ./...
GOPROXY="$STATICCHECK_GOPROXY" "$GO" run -exec "env GOOS=windows GOARCH=amd64" "$STATICCHECK" ./...
"$GO" test -count=1 -vet=off ./...

while IFS= read -r -d '' f; do
  if [ -f "$f" ]; then
    bash -n "$f"
  fi
done < <(git ls-files -z --cached --others --exclude-standard -- '*.sh')

echo "check: ok"
