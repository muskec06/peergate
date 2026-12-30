#!/usr/bin/env bash
# Applies the example plan to the lab with OpenTofu and the official provider.
# Needs the lab (scripts/lab.sh up). It leaves the plan in the lab and its state
# in data/plan-test, so that the next run continues from there. Command output:
# /tmp/plan-test.log.
set -euo pipefail
cd "$(dirname "$0")/.."

tofu_image=ghcr.io/opentofu/opentofu:1.13.14
log=/tmp/plan-test.log
lab=data/lab/lab.env
work=$PWD/data/plan-test
die() {
  echo "plan-test: FAILED: $*" >&2
  echo "plan-test: details in $log" >&2
  exit 1
}
. scripts/lib.sh

echo "== $(date -u)" >"$log"
grep -qs '^LAB_SETUP_KEY=' "$lab" || die "the lab is not up"
. "$lab"
API_TOKEN=$LAB_API_TOKEN
nb=$LAB_API_URL/api

# The token goes through the environment, so that it is not in the process list.
export NB_PAT=$LAB_API_TOKEN NB_MANAGEMENT_URL=$LAB_API_URL
export TOFU_IMAGE=$tofu_image TOFU_CA=${SSL_CERT_FILE:-/etc/ssl/certs/ca-certificates.crt} TOFU_WORK=$work
tofu() {
  echo "== tofu $*" >>"$log"
  (cd "$work" && ./tofu "$@" -no-color) >>"$log" 2>&1
}
# apply [STATE [CODE]]: as a person does it, look first and then confirm.
apply() {
  local state=${1:-$work} code=${2:-} out=$work/apply.txt
  if [ -z "$code" ]; then
    "$work/peergate" plan apply --state "$state" --tofu "$work/tofu" "$work/plan" >"$out" 2>>"$log" && return
    code=$(sed -n 's/.*--confirm //p' "$out")
    [ -n "$code" ] || return 1
  fi
  "$work/peergate" plan apply --state "$state" --tofu "$work/tofu" --confirm "$code" "$work/plan" >"$out" 2>&1 || {
    cat "$out" >>"$log"
    return 1
  }
  cat "$out" >>"$log"
}
export_plan() { "$work/peergate" plan export "$work/plan" "$work/main.tf.json" >>"$log" 2>&1 || die "export"; }
# differs: what "peergate plan diff" says; fails if OpenTofu does not agree.
differs() {
  local ours=0 theirs=0
  "$work/peergate" plan diff "$work/plan" >"$work/diff.txt" 2>>"$log" || ours=$?
  tofu plan -detailed-exitcode || theirs=$?
  cat "$work/diff.txt" >>"$log"
  [ "$ours" = "$theirs" ] || die "exit code of plan diff is $ours, of tofu plan $theirs"
  [ "$ours" != 1 ] || die "plan diff"
  [ "$ours" = 2 ]
}
unchanged() { ! differs || die "$1"; }
group() { api GET "$nb/groups" | jq -ce --arg n "$1" '.[] | select(.name == $n)'; }
is_member() { group pg/role/engineers | jq -e --arg p "$peer" 'any(.peers[]; .id == $p)' >>"$log"; }
default_policy() { api GET "$nb/policies" | jq -S '.[] | select(.name == "Default")'; }

mkdir -p "$work/plan"
go build -o "$work/peergate" ./cmd/peergate
write_tofu
cp -r examples/plan/. "$work/plan/"
default=$(default_policy)

export_plan
tofu init || die "tofu init"
apply || die "the first apply"
unchanged "a second apply would change something"

# Devices join groups when they are enrolled, not through the plan.
peer=$(api GET "$nb/peers" | jq -r '.[0].id')
engineers=$(group pg/role/engineers | jq -r .id)
api PUT "$nb/groups/$engineers" "{\"name\": \"pg/role/engineers\", \"peers\": [\"$peer\"]}" >>"$log" || die "could not add a member"
is_member || die "the member was not added"
unchanged "a new member of a group looks like a change of the plan"

sed -i 's/ports: \[502\]/ports: [502, 503]/; s/description: Modbus/description: Costs ${5} and %{more}/' "$work/plan/organization.yaml"
sed -i 's/Konya solar plant/Konya 1/; s/10\.200\.1\.0/10.200.9.0/' "$work/plan/sites/konya.yaml"
export_plan
differs || die "the change is not seen"
grep -qF '"10.200.1.0/24" -> "10.200.9.0/24"' "$work/diff.txt" || die "the new address is not shown"
! apply "$work" 00000000 || die "a wrong code was accepted"
grep -q 'not the ones that were confirmed' "$work/apply.txt" || die "no message for a wrong code"
mkdir -p "$work/lost"
! apply "$work/lost" || die "applied with a lost state"
grep -q 'nothing was applied' "$work/apply.txt" || die "no message for a lost state"
differs || die "something was changed without the right code and state"
apply || die "the second apply"
unchanged "an apply after the change would change something"
is_member || die "the apply removed a member"
api GET "$nb/policies" | jq -e '.[] | select(.name == "pg/access/read-inverters") | .description == "Costs ${5} and %{more}" and .rules[0].ports == ["502", "503"]' >>"$log" ||
  die "the changed rule is not in NetBird"

# A change by hand.
policy=$(api GET "$nb/policies" | jq -c '.[] | select(.name == "pg/access/engineers-solar")')
api PUT "$nb/policies/$(jq -r .id <<<"$policy")" "$(jq '.enabled = false | .rules |= map(.sources |= map(.id) | .destinations |= map(.id))' <<<"$policy")" >>"$log" ||
  die "could not change a policy"
differs || die "a change by hand is not seen"
grep -qF 'enabled: "false" -> "true"' "$work/diff.txt" || die "a change by hand is not shown"
apply || die "the third apply"
unchanged "the change by hand is still there"

# A site goes, and with it its groups, which the policies use until then.
printf 'name: Short\ntags: [solar]\nlans: {plant: {cidr: 192.168.77.0/24}}\n' >"$work/plan/sites/short.yaml"
apply || die "a new site"
group pg/gateway/short >>"$log" || die "the new site has no group"
"$work/peergate" key gateway short >/dev/null 2>>"$log" || die "a key for the new site"
short=$(group pg/gateway/short | jq -r .id)
api PUT "$nb/groups/$short" "{\"name\": \"pg/gateway/short\", \"peers\": [\"$peer\"]}" >>"$log" || die "could not add a member to the new site"
mv "$work/plan/sites/short.yaml" "$work/short.yaml"
apply || die "a site could not be taken out of the plan"
unchanged "something of the site is left"
! group pg/gateway/short >>"$log" || die "the group of the site is left"
api GET "$nb/setup-keys" | jq -e 'all(.[]; .name | contains("gateway short") | not)' >>"$log" || die "the key of the site is left"
is_member || die "the device of the site has lost its other group"

[ "$(default_policy)" = "$default" ] || die "a policy outside the plan was changed"

# Every change of NetBird's own log that belongs to the plan is in ours, too.
audit=$work/audit.jsonl
jq -es 'group_by(.id) | all(length == 2 and .[0].event == "begin" and .[1].event == "done")' "$audit" >>"$log" || die "the audit log has a change without a good end"
for what in 'pg/access/read-inverters' '10.200.9.0/24'; do
  jq -es --arg w "$what" 'any(.[]; .event == "begin" and (.request // {} | .. | strings | contains($w)))' "$audit" >>"$log" || die "$what is not in the audit log"
done
! grep -qF "$LAB_API_TOKEN" -r "$work" || die "the token is in a file"
echo "plan-test: passed in ${SECONDS}s"
