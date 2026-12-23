# Records docs/user/assets/devcontainer-service.gif. Run docs/demo/record.sh
# from the repository root; it runs this tape inside docs/demo/Dockerfile,
# which installs the real /usr/local/bin/trowel-service launcher via
# features/src/trowel/install.sh.

Output docs/user/assets/devcontainer-service.gif

Require trowel-service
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
Type `rm -rf /tmp/trowel-dc /tmp/trowel-tutorial /etc/trowel/conf.d/* /run/openbao/secrets/trowel.env && mkdir -p /tmp/trowel-dc /tmp/trowel-tutorial /etc/trowel/conf.d /run/openbao/secrets && cd /vhs` Enter
Type `cp docs/user/examples/tutorial-trowel.yml /etc/trowel/config.yml` Enter
Type `printf 'ORDERS_SECRET=sample-orders-secret\nDEPLOY_TOKEN=sample-deploy-token\n' > /run/openbao/secrets/trowel.env` Enter
Type `nats-server --jetstream --store_dir /tmp/trowel-dc/js >/tmp/trowel-dc/nats.log 2>&1 &` Enter
Sleep 1s
Type `nats stream add ORDERS --subjects 'orders.>,dlq.>' --defaults >/dev/null` Enter
Type `export PS1='$ '` Enter
Type "clear" Enter
Show

Sleep 500ms
Type `cat /run/openbao/secrets/trowel.env` Enter
Sleep 2s
Type `/usr/local/bin/trowel-service 2>/tmp/trowel-dc/trowel.log &` Enter
Sleep 2s
Type `curl -si http://127.0.0.1:8080/readyz | grep -E 'HTTP|ready'` Enter
Sleep 2s
Type `cp docs/user/examples/tutorial-snippet.yml /etc/trowel/conf.d/10-deploy.yml` Enter
Sleep 2s
Type `grep '"config reloaded"' /tmp/trowel-dc/trowel.log | tail -n 1 | jq -c '{msg, snippets}'` Enter
Sleep 2s
Type `curl -si http://127.0.0.1:8080/hooks/deploy -H 'X-Deploy-Token: sample-deploy-token' -d '{"env":"devcontainer"}' | head -n 1` Enter
Sleep 4s
