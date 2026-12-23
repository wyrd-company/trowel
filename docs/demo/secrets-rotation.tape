# Records docs/user/assets/secrets-rotation.gif. Run docs/demo/record.sh from
# the repository root; it runs this tape inside docs/demo/Dockerfile.

Output docs/user/assets/secrets-rotation.gif

Require trowel
Require nats-server
Require nats
Require curl
Require jq

Set Shell "bash"
Set FontSize 18
Set Width 1280
Set Height 800
Set Theme "Catppuccin Mocha"
Set Padding 24
Set TypingSpeed 35ms

Hide
Type `rm -rf /tmp/trowel-secrets && mkdir -p /tmp/trowel-secrets && cd /vhs` Enter
Type `printf 'token-v1\n' > /tmp/trowel-secrets/token.txt` Enter
Type `cat <<'EOF' > /tmp/trowel-secrets/config.yml` Enter
Type `server:` Enter
Type `  listen: 127.0.0.1:8080` Enter
Type `nats:` Enter
Type `  url: nats://127.0.0.1:4222` Enter
Type `webhooks:` Enter
Type `  - path: /hooks/deploy` Enter
Type `    subject: orders.deploy` Enter
Type `    verify:` Enter
Type `      static:` Enter
Type `        header: X-Deploy-Token` Enter
Type `        secret_file: /tmp/trowel-secrets/token.txt` Enter
Type `EOF` Enter
Type `nats-server --jetstream --store_dir /tmp/trowel-secrets/js >/tmp/trowel-secrets/nats.log 2>&1 &` Enter
Sleep 1s
Type `nats stream add ORDERS --subjects 'orders.>' --defaults >/dev/null` Enter
Type `trowel -config /tmp/trowel-secrets/config.yml 2>/tmp/trowel-secrets/trowel.log &` Enter
Type `TROWEL_PID=$!` Enter
Sleep 2s
Type `export PS1='$ '` Enter
Type "clear" Enter
Show

Sleep 500ms
Type `curl -si localhost:8080/hooks/deploy -H 'X-Deploy-Token: token-v1' -d '{}' | head -n 1` Enter
Sleep 2s
Type `printf 'token-v2\n' > /tmp/trowel-secrets/token.txt && kill -HUP "$TROWEL_PID"` Enter
Sleep 2s
Type `grep '"config reloaded"' /tmp/trowel-secrets/trowel.log | tail -n 1 | jq -c '{msg, snippets}'` Enter
Sleep 2s
Type `curl -si localhost:8080/hooks/deploy -H 'X-Deploy-Token: token-v1' -d '{}' | head -n 1` Enter
Sleep 2s
Type `curl -si localhost:8080/hooks/deploy -H 'X-Deploy-Token: token-v2' -d '{}' | head -n 1` Enter
Sleep 4s
