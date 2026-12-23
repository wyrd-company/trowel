# Records docs/user/assets/dlq-replay.gif. Run docs/demo/record.sh from the
# repository root; it runs this tape inside docs/demo/Dockerfile.

Output docs/user/assets/dlq-replay.gif

Require trowel
Require nats-server
Require nats
Require jq

Set Shell "bash"
Set FontSize 18
Set Width 1280
Set Height 800
Set Theme "Catppuccin Mocha"
Set Padding 24
Set TypingSpeed 35ms

Hide
Type `rm -rf /tmp/trowel-dlq && mkdir -p /tmp/trowel-dlq && cd /vhs` Enter
Type `cat <<'EOF' > /tmp/trowel-dlq/config.yml` Enter
Type `server:` Enter
Type `  listen: 127.0.0.1:8080` Enter
Type `nats:` Enter
Type `  url: nats://127.0.0.1:4222` Enter
Type `subjects:` Enter
Type `  - name: notify` Enter
Type `    subject: orders.created` Enter
Type `    consumer:` Enter
Type `      deliver_policy: new` Enter
Type `      max_deliver: 1` Enter
Type `      dlq_subject: dlq.orders` Enter
Type `    destinations:` Enter
Type `      - name: worker` Enter
Type `        command:` Enter
Type `          argv: ["sh", "-c", "test -f /tmp/trowel-dlq/ready && cat >> /tmp/trowel-dlq/ok.txt"]` Enter
Type `EOF` Enter
Type `nats-server --jetstream --store_dir /tmp/trowel-dlq/js >/tmp/trowel-dlq/nats.log 2>&1 &` Enter
Sleep 1s
Type `nats stream add ORDERS --subjects 'orders.>,dlq.>' --defaults >/dev/null` Enter
Type `trowel -config /tmp/trowel-dlq/config.yml 2>/tmp/trowel-dlq/trowel.log &` Enter
Sleep 2s
Type `nats pub orders.created '{"id":"A-2002"}' >/dev/null` Enter
Sleep 2s
Type `export PS1='$ '` Enter
Type "clear" Enter
Show

Sleep 500ms
Type `nats stream get ORDERS 2 --json | jq -r '{subject, seq, payload: (.data | @base64d)}'` Enter
Sleep 3s
Type `touch /tmp/trowel-dlq/ready` Enter
Sleep 1s
Type `tmp=$(mktemp) && msg=$(nats stream get ORDERS 2 --json) && b64=$(printf '%s' "$msg" | jq -er '.data // ""') && printf '%s' "$b64" | base64 -d > "$tmp" && nats pub --no-templates --force-stdin orders.created < "$tmp"; rm -f "$tmp"` Enter
Sleep 2s
Type `cat /tmp/trowel-dlq/ok.txt` Enter
Sleep 4s
