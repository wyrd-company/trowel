# Records docs/user/assets/devcontainer-service.gif. Run docs/demo/record.sh
# from the repository root; it runs this tape inside docs/demo/Dockerfile.

Output docs/user/assets/devcontainer-service.gif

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
Type `rm -rf /tmp/trowel-dc /tmp/trowel-tutorial && mkdir -p /tmp/trowel-dc/etc/conf.d /tmp/trowel-dc/secrets /tmp/trowel-tutorial && cd /vhs` Enter
Type `cp docs/user/examples/tutorial-trowel.yml /tmp/trowel-dc/etc/config.yml` Enter
Type `printf 'ORDERS_SECRET=sample-orders-secret\nDEPLOY_TOKEN=sample-deploy-token\n' > /tmp/trowel-dc/secrets/trowel.env` Enter
Type `nats-server --jetstream --store_dir /tmp/trowel-dc/js >/tmp/trowel-dc/nats.log 2>&1 &` Enter
Sleep 1s
Type `nats stream add ORDERS --subjects 'orders.>,dlq.>' --defaults >/dev/null` Enter
Type `export PS1='$ '` Enter
Type "clear" Enter
Show

Sleep 500ms
Type `cat /tmp/trowel-dc/secrets/trowel.env` Enter
Sleep 2s
Type `(set -a; . /tmp/trowel-dc/secrets/trowel.env; set +a; exec trowel -config /tmp/trowel-dc/etc/config.yml) 2>/tmp/trowel-dc/trowel.log &` Enter
Sleep 2s
Type `curl -si http://127.0.0.1:8080/readyz | grep -E 'HTTP|ready'` Enter
Sleep 2s
Type `cp docs/user/examples/tutorial-snippet.yml /tmp/trowel-dc/etc/conf.d/10-deploy.yml` Enter
Sleep 2s
Type `grep '"config reloaded"' /tmp/trowel-dc/trowel.log | tail -n 1 | jq -c '{msg, snippets}'` Enter
Sleep 2s
Type `curl -si http://127.0.0.1:8080/hooks/deploy -H 'X-Deploy-Token: sample-deploy-token' -d '{"env":"devcontainer"}' | head -n 1` Enter
Sleep 4s
