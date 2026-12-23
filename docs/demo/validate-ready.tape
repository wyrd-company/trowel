# Records docs/user/assets/validate-ready.png. Run docs/demo/record.sh from
# the repository root; it runs this tape inside docs/demo/Dockerfile.

Require trowel
Require nats-server
Require nats
Require curl
Require jq

Set Shell "bash"
Set FontSize 18
Set Width 1280
Set Height 640
Set Theme "Catppuccin Mocha"
Set Padding 24
Set TypingSpeed 10ms

Hide
Type `rm -rf /tmp/trowel-install && mkdir -p /tmp/trowel-install && cd /vhs` Enter
Type `cp docs/user/examples/tutorial-trowel.yml /tmp/trowel-install/config.yml` Enter
Type `nats-server --jetstream --store_dir /tmp/trowel-install/js >/tmp/trowel-install/nats.log 2>&1 &` Enter
Sleep 1s
Type `nats stream add ORDERS --subjects 'orders.>,dlq.>' --defaults >/dev/null` Enter
Type `export ORDERS_SECRET=sample-orders-secret PS1='$ '` Enter
Type "clear" Enter
Show

Type `trowel -config /tmp/trowel-install/config.yml -validate 2>&1 | jq -c '{msg, snippets, webhooks, subjects}'` Enter
Sleep 1s
Type `trowel -config /tmp/trowel-install/config.yml 2>/tmp/trowel-install/trowel.log &` Enter
Sleep 2s
Type `curl -si http://127.0.0.1:8080/healthz | grep -E 'HTTP|ok'` Enter
Sleep 1s
Type `curl -si http://127.0.0.1:8080/readyz | grep -E 'HTTP|ready'` Enter
Sleep 1s
Screenshot docs/user/assets/validate-ready.png
Sleep 500ms
