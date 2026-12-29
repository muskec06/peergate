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

step "two bare servers, reached by SSH with a key"
machines server standby computer mail
admin_ssh server standby

pair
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
console
(cd web && node e2e/standby.mjs http://localhost:8480 ayse <<<"$password") >>"$log" 2>&1 || die "the page Backups is not green"

login

step "the relay of the standby is off"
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
