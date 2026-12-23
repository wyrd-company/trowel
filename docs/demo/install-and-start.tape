# Records docs/user/assets/install-and-start.gif. Run docs/demo/record.sh from
# the repository root; it runs this tape inside docs/demo/Dockerfile.

Output docs/user/assets/install-and-start.gif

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
Type `rm -rf /tmp/trowel-install-wf && mkdir -p /tmp/trowel-install-wf/etc/conf.d && cd /vhs` Enter
Type `nats-server --jetstream --store_dir /tmp/trowel-install-wf/js >/tmp/trowel-install-wf/nats.log 2>&1 &` Enter
Sleep 1s
Type `nats stream add EVENTS --subjects 'github.>,dlq.>' --defaults >/dev/null` Enter
Type `export PS1='$ '` Enter
Type "clear" Enter
Show

Sleep 500ms
Type `install -m 0644 config.example.yml /tmp/trowel-install-wf/etc/config.yml` Enter
Sleep 1s
Type `export NATS_URL=nats://127.0.0.1:4222 GITHUB_WEBHOOK_SECRET=sample-gh DEPLOY_HMAC_SECRET=sample-deploy` Enter
Sleep 1s
Type `trowel -config /tmp/trowel-install-wf/etc/config.yml -validate 2>&1 | jq -c '{msg, snippets, webhooks, subjects}'` Enter
Sleep 2s
Type `trowel -config /tmp/trowel-install-wf/etc/config.yml 2>/tmp/trowel-install-wf/trowel.log &` Enter
Sleep 2s
Type `curl -si http://127.0.0.1:8080/healthz | grep -E 'HTTP|ok'` Enter
Sleep 1s
Type `curl -si http://127.0.0.1:8080/readyz | grep -E 'HTTP|ready'` Enter
Sleep 4s
