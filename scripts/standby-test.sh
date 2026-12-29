#!/usr/bin/env bash
# The second step of the pilot without real servers: a standby beside the primary, both
# as bare Debian machines (scripts/server-lib.sh), with everything that docs/ tells to do
# there: DNS names of the relays, copies of the backups over SSH, all timers, the console
# through an SSH tunnel, and alerts by mail. Command output: /tmp/standby-test.log.
set -euo pipefail
cd "$(dirname "$0")/.."
name=standby-test
MAIL_PASSWORD=$(openssl rand -hex 16)
export MAIL_PASSWORD
. scripts/server-lib.sh
[ -d internal/web/dist/assets ] || die "build the console first: cd web && npm run build"
at() { local host=$1; shift; "$@"; } # at SERVER COMMAND...: a function on the other server
ssh=(ssh -o BatchMode=yes -o IdentityFile=/root/admin -o UserKnownHostsFile=/root/known_hosts)
computer() { dc exec -T computer "$@"; }
domain_args=(--domain "$domain" --acme-email owner@pilot.test --relays "relay1.pilot.test,relay2.pilot.test" --out /opt/peergate)

step "two bare servers, reached by SSH with a key"
machines server standby computer mail
computer sh -c 'ssh-keygen -q -t ed25519 -N "" -C owner -f /root/admin && cat /root/admin.pub' >"$work/admin.pub"
for host in server standby; do
  # As in docs/deploy/hardening.md. A provider puts the key of the owner there.
  on sh -c 'ssh-keygen -A && install -d -m 700 /root/.ssh && install -m 600 /work/admin.pub /root/.ssh/authorized_keys &&
    printf "PasswordAuthentication no\nPermitRootLogin prohibit-password\n" >/etc/ssh/sshd_config.d/peergate.conf && systemctl restart ssh' >>"$log" 2>&1 || die "sshd on the $host"
done
host=server
for r in relay1 relay2; do computer "${ssh[@]}" -o StrictHostKeyChecking=accept-new root@$r.pilot.test true 2>>"$log" || die "SSH to $r"; done

step "the primary, as in step 01"
peergate init --role primary "${domain_args[@]}" || die "init"
adapt
token "$DNS_TOKEN"
on env NB_SETUP_PAT_ENABLED=true peergate start --dir /opt/peergate >>"$log" 2>&1 || die "start"

step "the standby"
computer sh -c "${ssh[*]} root@relay1.pilot.test cat /opt/peergate/.env | ${ssh[*]} root@relay2.pilot.test 'umask 077; cat >/root/primary.env'" >>"$log" 2>&1 || die "the secrets"
host=standby
peergate init --role standby "${domain_args[@]}" --secrets /root/primary.env || die "init of the standby"
adapt
token "$DNS_TOKEN2"
check
on sh -c 'cd /opt/peergate && docker compose up -d' >>"$log" 2>&1 || die "the start of the standby"
host=server
wait_for 90 server "the certificate" certified $domain
# The standby does not show its certificate for the domain, but has to have one.
ready() { peergate check host --dir /opt/peergate; grep -q '^pass  certificate' "$work/said" && grep -q '^pass  relay cert' "$work/said"; }
for host in server standby; do
  trust
  wait_for 90 "$host" "the certificates of the $host" ready
  check
done
netbird_runs() { on sh -c 'cd /opt/peergate && docker compose ps -q --status running netbird-server' | grep .; }
! netbird_runs || die "NetBird runs on the standby"

step "copies of the backups, both ways, and all timers on both"
host=server
password=$(openssl rand -hex 16)
on peergate setup --url $url --email owner@pilot.test --name Owner --token <<<"$password" >"$work/token" 2>>"$log" || die "setup"
API_TOKEN=$(cat "$work/token")
# shellcheck disable=SC2034 # used by lib.sh
CURL_OPTS=(--cacert "$work/root.crt" --resolve "$domain:443:1.2.0.10")
"$work/peergate" backup keygen --out "$work/backup.key" >"$work/keygen.txt"
for host in server standby; do
  services
  on ssh-keygen -q -t ed25519 -N "" -C "" -f /etc/peergate/pull-key
  on cat /etc/peergate/pull-key.pub >"$work/$host.pub"
  option PEERGATE_BACKUP "--recipient $(grep -o 'age1[a-z0-9]*' "$work/keygen.txt")"
done
for pair in "server standby relay2" "standby server relay1"; do
  read -r host other relay <<<"$pair"
  at "$other" on sh -c "echo 'command=\"/usr/local/bin/peergate backup serve --out /var/backups/peergate --domain $domain\",restrict $(cat "$work/$host.pub")' >>/root/.ssh/authorized_keys"
  on ssh -i /etc/peergate/pull-key -o UserKnownHostsFile=/etc/peergate/known_hosts -o StrictHostKeyChecking=accept-new root@$relay.pilot.test </dev/null >>"$log" 2>&1 || true
  option PEERGATE_PULL "--from root@$relay.pilot.test --ssh-key /etc/peergate/pull-key --known-hosts /etc/peergate/known_hosts"
done
for host in server standby; do on systemctl enable --now peergate-start.timer peergate-backup.timer peergate-pull.timer >>"$log" 2>&1 || die "the timers"; done
service() { on systemctl start "$1" >>"$log" 2>&1 || die "$1 on the $host"; }
copies() { on sh -c 'ls /var/backups/peergate/*.age 2>/dev/null | wc -l'; }
for host in standby server; do service peergate-backup; done
[ "$(at standby copies)" = 0 ] || die "the standby made a backup"
for host in server standby; do service peergate-pull; done
[ "$(at standby copies)" = 1 ] || die "the standby has no copy"
for host in server standby; do peergate check backups --dir /opt/peergate --out /var/backups/peergate || die "check backups on the $host"; done
# The copy of the standby is tried on the computer of the owner; and so is the way to a failover, which is refused as long as the primary answers.
computer sh -c "mkdir /work/copy && scp ${ssh[*]:1} 'root@relay2.pilot.test:/var/backups/peergate/*.age' /work/copy/ && chmod 644 /work/copy/*" >>"$log" 2>&1 || die "scp"
"$work/peergate" restore --file "$(ls "$work"/copy/*.age)" --key "$work/backup.key" --verify >>"$log" 2>&1 || die "the copy is not good"
computer "${ssh[@]}" root@relay2.pilot.test peergate failover --dir /opt/peergate --backups /var/backups/peergate >"$work/said" 2>&1 || true
cat "$work/said" >>"$log"
grep -q 'the other server is active.*relay1.pilot.test' "$work/said" || die "the failover while the primary is up: $(cat "$work/said")"

step "a device sees both relays"
new_setup_key $url
export SETUP_KEY
dc up -d device-a device-b >>"$log" 2>&1 || die "the devices"
for d in device-a device-b; do wait_for 60 "$d" "$d to reach the other device" client_connected "$d"; done
# It lists both STUN servers, but only the relays it uses: one or two.
relays() { dc exec -T device-a netbird status --json | jq -e '.relays | .total >= 3 and .available == .total'; }
wait_for 30 device-a "both STUN servers and the relays in use" relays

step "the console through a tunnel, and alerts by mail"
host=server
auditor=$(api POST $url/api/users '{"name":"peergate","role":"auditor","auto_groups":[],"is_service_user":true}' | jq -r .id)
api POST "$url/api/users/$auditor/tokens" '{"name":"console","expires_in":30}' | jq -r .plain_token | on sh -c 'umask 077; cat >/etc/peergate/netbird-token'
on peergate user add ayse operator <<<"$password" >>"$log" 2>&1 || die "the user of the console"
on sh -c 'umask 077; cat >/etc/peergate/alerts.yaml' <<'EOF'
name: Pilot
language: tr
email:
  server: smtp.pilot.test:587
  user: alerts@pilot.test
  password_file: /etc/peergate/smtp-password
  from: peergate <alerts@pilot.test>
  to: [ops@pilot.test]
EOF
on sh -c 'umask 077; cat >/etc/peergate/smtp-password' <<<wrong
says 'does not accept the login' alert test /etc/peergate/alerts.yaml || die "a wrong mail password: $(cat "$work/said")"
on sh -c 'umask 077; cat >/etc/peergate/smtp-password' <<<"$MAIL_PASSWORD"
peergate alert test /etc/peergate/alerts.yaml || die "the test alert"
# Something is a problem after 5 seconds instead of 2 minutes, to save the test time.
option PEERGATE_SERVE "--dir /opt/peergate --netbird-url $url --netbird-token /etc/peergate/netbird-token --alerts /etc/peergate/alerts.yaml --problem-delay 5s --interval 5s"
on systemctl enable --now peergate-serve >>"$log" 2>&1 || die "the console"
tunnel() {
  dc exec -T -d computer "${ssh[@]}" -N -L 8480:127.0.0.1:8480 root@relay1.pilot.test
  wait_for 20 server "the console" curl -sf --noproxy '*' http://localhost:8480/healthz
}
tunnel
(cd web && node e2e/standby.mjs http://localhost:8480 ayse <<<"$password") >>"$log" 2>&1 || die "the page Backups is not green"

session=$(curl -sS --noproxy '*' -D - -o /dev/null -H 'Content-Type: application/json' -d @- http://localhost:8480/api/v1/login \
  <<<"{\"name\":\"ayse\",\"password\":\"$password\"}" | sed -n 's/^Set-Cookie: \(__Host-peergate=[^;]*\).*/\1/p')
ask() { curl -sSf --noproxy '*' -H @- "http://localhost:8480/api/v1/$1" <<<"Cookie: $session" | tee -a "$log"; }

step "the relay of the standby is off"
# mailed TEXT: a message with it has come. The last lines of a message are the same in all.
mailed() { grep -lF -e "$1" "$work"/mail/*.txt; }
wait_for 20 mail "the test mail" mailed "Uyarılar çalışıyor"
at standby on sh -c 'cd /opt/peergate && docker compose stop -t 1 relay' >>"$log" 2>&1 || die "stop the relay"
on systemctl restart peergate-serve # it looks at the standby at its start, then every minute
wait_for 60 mail "the alert" mailed "Yedek sunucunun aktarma sunucusu yanıt vermiyor. Ana"
for d in device-a device-b; do wait_for 60 "$d" "$d to reach the other device" client_connected "$d"; done
at standby on sh -c 'cd /opt/peergate && docker compose start relay' >>"$log" 2>&1 || die "start the relay"

step "a power cut: both servers start again"
began=$SECONDS
dc kill server standby >>"$log" 2>&1
dc start server standby >>"$log" 2>&1 || die "the start of both"
for host in server standby; do wait_for 60 "$host" "Docker after the power cut" on docker info; done
host=server
wait_for 120 server "NetBird after the power cut" api GET "$url/api/groups"
tell "NetBird back $((SECONDS - began))s after the power cut"
wait_for 90 mail "the message that the relay is back" mailed "Yedek sunucunun aktarma sunucusu yanıt vermiyor ("
for d in device-a device-b; do wait_for 60 "$d" "$d to reach the other device after the power cut" client_connected "$d"; done
wait_for 30 device-a "both STUN servers and the relays in use" relays
tunnel
quiet() { ask health | jq -e '.open == []'; }
wait_for 90 server "the end of all problems" quiet
for host in server standby; do check; done
! netbird_runs || die "NetBird runs on the standby"
at standby on systemctl is-active peergate-start.timer peergate-backup.timer peergate-pull.timer >>"$log" || die "the timers of the standby"
! grep -rqF -e "$DNS_TOKEN" -e "$DNS_TOKEN2" -e "$password" -e "$MAIL_PASSWORD" "$log" "$work/mail" || die "a secret is in the log or in a mail"
echo "$name: passed in ${SECONDS}s"
