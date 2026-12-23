# Records docs/user/assets/reload.gif. Run docs/demo/record.sh (task demo) from
# the repository root; it runs this tape inside docs/demo/Dockerfile.

Output docs/user/assets/reload.gif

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
Type `rm -rf /tmp/trowel-reload /tmp/trowel-tutorial && mkdir -p /tmp/trowel-reload/conf.d /tmp/trowel-tutorial && cd /vhs` Enter
Type `cp docs/user/examples/tutorial-trowel.yml /tmp/trowel-reload/config.yml` Enter
Type `nats-server --jetstream --store_dir /tmp/trowel-reload/js >/tmp/trowel-reload/nats.log 2>&1 &` Enter
Sleep 1s
Type `nats stream add ORDERS --subjects 'orders.>,dlq.>' --defaults >/dev/null` Enter
Type `export ORDERS_SECRET=sample-orders-secret DEPLOY_TOKEN=sample-deploy-token PS1='$ '` Enter
Type `trowel -config /tmp/trowel-reload/config.yml 2>/tmp/trowel-reload/trowel.log &` Enter
Sleep 2s
Type "clear" Enter
Show

Sleep 500ms
Type `curl -si localhost:8080/hooks/deploy -H 'X-Deploy-Token: sample-deploy-token' -d '{"release":"0.4.0"}' | head -n 1` Enter
Sleep 2s

Type `cp docs/user/examples/tutorial-snippet.yml /tmp/trowel-reload/conf.d/10-deploy.yml` Enter
Sleep 2s
Type `trowel -config /tmp/trowel-reload/config.yml -validate 2>&1 | jq -c '{msg, snippets, webhooks, subjects}'` Enter
Sleep 2s
Type `grep '"config reloaded"' /tmp/trowel-reload/trowel.log | tail -n 1 | jq -c '{msg, snippets}'` Enter
Sleep 2s

Type `curl -si localhost:8080/hooks/deploy -H 'X-Deploy-Token: sample-deploy-token' -d '{"release":"0.4.0"}' | head -n 1` Enter
Sleep 2s
Type `cat /tmp/trowel-tutorial/deliveries.txt` Enter
Sleep 4s
