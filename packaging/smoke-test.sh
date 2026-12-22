#!/usr/bin/env bash
# Installs nothing: run it AFTER webonium-daemon and webonium-shell are installed
# (CI does this inside a clean Debian trixie container). Run as root.
#   packaging/smoke-test.sh <path-to-examples-dir>
set -euo pipefail
EX="${1:?examples dir}"
id smoke >/dev/null 2>&1 || useradd -m smoke
RUN=/tmp/smoke-run; rm -rf "$RUN"; mkdir -p "$RUN"; chown smoke "$RUN"; chmod 700 "$RUN"
cp -r "$EX" /tmp/smoke-examples; chown -R smoke /tmp/smoke-examples

as() { su smoke -s /bin/bash -c "export XDG_RUNTIME_DIR=$RUN HOME=/home/smoke LANG=pt_BR.UTF-8; $*"; }

as "nohup webonium-daemon >/tmp/smoke-daemon.log 2>&1 &"
for _ in $(seq 1 50); do curl -fs -o /dev/null http://127.0.0.1:7071/shell/ && break; sleep 0.2; done
curl -fs -o /dev/null http://127.0.0.1:7071/shell/ || { cat /tmp/smoke-daemon.log; echo "FAIL: shell not served"; exit 1; }
echo "ok: shell is served"

test "$(curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:7071/v1/apps)" = 401
echo "ok: API refuses requests without a token"

as "cd /tmp/smoke-examples && webonium app pack hello -o /tmp/smoke-examples/hello.appw"
as "webonium app install /tmp/smoke-examples/hello.appw"
as "webonium app list" | grep -q org.webonium.hello
echo "ok: app packed, installed and listed"

curl -fs --resolve org.webonium.hello.apps.localhost:7070:127.0.0.1 \
  http://org.webonium.hello.apps.localhost:7070/ | grep -qi "<h1"
curl -fs --resolve org.webonium.hello.apps.localhost:7070:127.0.0.1 \
  http://org.webonium.hello.apps.localhost:7070/__webonium/sdk.js | grep -q "WeboniumError"
echo "ok: app and SDK are served on the app origin"

TOKEN="$(cat "$RUN/webonium/cli.token")"
curl -fs -H "Authorization: Bearer $TOKEN" http://127.0.0.1:7071/v1/power | grep -q '"battery"'
code="$(curl -s -o /dev/null -w '%{http_code}' -H "Authorization: Bearer $TOKEN" http://127.0.0.1:7071/v1/audio)"
test "$code" = 200 -o "$code" = 503   # 503 = no wpctl in this container, which is fine
echo "ok: system API answers (power, audio)"

as "webonium app remove org.webonium.hello"
! as "webonium app list" | grep -q org.webonium.hello
echo "ok: app removed"
echo "SMOKE TEST PASSED"
