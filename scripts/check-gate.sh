#!/usr/bin/env bash
# UnderDoc with its own gate (T-39, docs/sign-in.md#the-built-in-gate): deploy/gate/compose.yml as it is shipped, with
# the published images of TinySesam and its Caddy (pinned there by digest), UnderDoc built from this checkout and
# PostgreSQL. This is the acceptance test of that file and of updates of its images; scripts/check-services.sh runs it.
#
#   1. The configuration of the gate loads in its image in each of the three ways an installation chooses: local accounts
#      only (deploy/gate/tinysesam.toml as it is), local accounts and an OpenID Connect provider mixed (its provider block
#      switched on, as the docs say), the provider only.
#   2. The stack runs mixed, the provider a made-up one on the stack's network (scripts/gate/idp.py). What an
#      administrator does in the gate's panel, scripts/gate/seed.py does once on the gate's volume before it starts:
#      UnderDoc's service account with an automation key, accounts with passwords, their sessions.
#   3. UnderDoc starts with the gate's account API and approvals on: its start checks the key against the gate, at the
#      gate's own address through Caddy, over TLS with Caddy's own CA.
#   4. The Go tests play the browser and the operator over TLS through Caddy (internal/account, internal/gateapi, tag
#      gate): the door without a sign-in, local accounts, the provider, the account API, the reset of access, the
#      approvals, and a file uploaded into the fresh volume of the content store and read back (T-132).
#   5. Signed mode alone (T-117, docs/sign-in.md#signed-mode): UnderDoc again without Caddy's address, so that only the
#      gate's signature counts; scripts/gate/mint_identity.py signs identity tokens with the gate's own key, and
#      TestSignedIdentityOfTheBuiltInGate sends them straight at UnderDoc beside Caddy: the valid one gets in, headers
#      without a token, headers changed beside a valid one, a token of another host and an expired one do not.
#      Then the gate gives underdoc-user, the role of UnderDoc's allowlist, the permission of administrators: the
#      running UnderDoc refuses the next invitation (T-158, TestRefusedInvitationAtTheBuiltInGate), and UnderDoc
#      started anew refuses to (T-131). TestTheBuiltInGateInvites of step 4 invited before.
#   6. Many tenants (T-116, docs/tenants.md#with-the-built-in-gate): the same stack again from fresh volumes, the gate
#      with the table [tenants] of TinySesam's template and two tenants (scripts/gate/seed_tenants.py), Caddy with the
#      sign-in hosts and the workspaces of the tenants in its two host names, UnderDoc with UNDERDOC_TENANTS=many and
#      its tenants. The Go tests (internal/account, tag gate, TestTenantsOfTheBuiltInGate…) keep the tenants apart
#      through every door, and refuse where the gate names another tenant than UnderDoc's for a host; in signed mode
#      with the issuer of each tenant (UNDERDOC_GATE_TENANT_ISSUER).
#
# Needs Docker (locally: sg docker -c scripts/check-gate.sh). Everything is this run's own: the project, the network,
# the volumes, ports on loopback chosen by Docker; it all goes at the end, also on failure.
set -euo pipefail
cd "$(dirname "$0")/.."

fail() { printf '✗ %s\n' "$1" >&2; exit 1; }

docker info >/dev/null 2>&1 || fail "the test of the gate needs Docker (locally: sg docker -c scripts/check-gate.sh)"

run="ud-gate-$$-$RANDOM"
work="$(mktemp -d)"
mkdir -m 0777 "$work/out"
mkdir -m 0755 "$work/folder" "$work/gate-secrets" "$work/postgres"
: >"$work/empty.env"
gate_image="$(sed -n 's/^    image: \(ghcr\.io\/ollornog\/tinysesam:.*\)$/\1/p' deploy/gate/compose.yml)"
[[ -n "$gate_image" ]] || fail "deploy/gate/compose.yml runs no TinySesam"

# The provider block switched on, as docs/sign-in.md tells an operator: the "#" in front of every oidc_ line goes.
grep -q '^#oidc_enabled = true$' deploy/gate/tinysesam.toml || fail "deploy/gate/tinysesam.toml has no provider block to switch on"
grep -q '^oidc_' deploy/gate/tinysesam.toml && fail "the provider block of deploy/gate/tinysesam.toml is optional: its lines start with #"
# A role of the run's own for the permissions of the app (T-98), which names no level of UnderDoc.
sed 's/^#\(oidc_[a-z_]* = \)/\1/; s/^available_roles = \[/available_roles = ["wiki-keepers", /' deploy/gate/tinysesam.toml >"$work/mixed.toml"
sed 's/^password_enabled = true/password_enabled = false/; s/^totp_enabled = true/totp_enabled = false/' "$work/mixed.toml" >"$work/provider.toml"
grep -q '^password_enabled = false' "$work/provider.toml" || fail "deploy/gate/tinysesam.toml does not switch the password on where the docs say"

# The networks of this run's own: two /24 next to each other below 10.231/16, chosen at random.
net=$((RANDOM % 125 * 2 + 2))
export UNDERDOC_GATE_SUBNET="10.231.$net.0/24" UNDERDOC_EDGE_SUBNET="10.231.$((net + 1)).0/24"
export UNDERDOC_GATE_RANGE="10.231.$net.0/25" UNDERDOC_EDGE_RANGE="10.231.$((net + 1)).0/25"
export UNDERDOC_GATE_CADDY_IP="10.231.$net.200" UNDERDOC_EDGE_CADDY_IP="10.231.$((net + 1)).200"
export TS_TLS=internal TS_AUTH_HOST=auth.example.com TS_APP_HOST=wiki.example.com
UNDERDOC_DB_PASSWORD="$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')"
UNDERDOC_APP_PASSWORD="$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')"
UNDERDOC_OIDC_CLIENT_SECRET="$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')"
export UNDERDOC_OIDC_CLIENT_SECRET
# The database's password and UnderDoc's key come from files alone, as compose.yml reads them (T-130): no variable of
# the run carries them.
# Two roles (T-157): the owner migrates, the pool logs in as underdoc_app, which postgres-init/ makes on the new volume.
(umask 022 && printf '%s\n' "$UNDERDOC_DB_PASSWORD" >"$work/postgres/password" &&
    printf '%s\n' "$UNDERDOC_APP_PASSWORD" >"$work/postgres/app-password" &&
    printf 'postgres://underdoc:%s@postgres:5432/underdoc?sslmode=disable\n' "$UNDERDOC_DB_PASSWORD" >"$work/out/migrate-database-url" &&
    printf 'postgres://underdoc_app:%s@postgres:5432/underdoc?sslmode=disable\n' "$UNDERDOC_APP_PASSWORD" >"$work/out/database-url" &&
    head -c 32 /dev/urandom | base64 >"$work/out/secret-key")
unset UNDERDOC_DB_PASSWORD UNDERDOC_APP_PASSWORD
# The gate reads the client secret from its file (oidc_client_secret_file), as an installation does; the made-up
# provider gets it as a variable.
(umask 022 && printf '%s\n' "$UNDERDOC_OIDC_CLIENT_SECRET" >"$work/gate-secrets/oidc-client-secret")

echo "▸ the gate's configuration in its image: local accounts, mixed, the provider only"
check_config() {
    # $1: the file. The gate is built as its server builds it, then let go; nothing listens.
    docker run --rm --read-only --tmpfs /tmp --tmpfs /data:mode=1777 --cap-drop ALL --security-opt no-new-privileges \
        -v "$1:/etc/tinysesam.toml:ro" -e TINYSESAM_CONFIG=/etc/tinysesam.toml -e TINYSESAM_BASE_URL="https://$TS_AUTH_HOST" \
        -e TINYSESAM_PROTECTED_HOSTS="$TS_APP_HOST" -e TINYSESAM_TRUSTED_PROXIES="$UNDERDOC_GATE_CADDY_IP/32" \
        -e TINYSESAM_OIDC_ISSUER=http://idp:9000 -v "$work/gate-secrets:/run/tinysesam:ro" \
        --entrypoint python "$gate_image" -I -c '
from tinysesam import TinySesam
from tinysesam.gateway import config_from_env
c = config_from_env()
with TinySesam(c):
    print("password" if c.password_enabled else "-", "oidc" if c.oidc_enabled else "-")
' 2>/dev/null | tail -1
}
[[ "$(check_config "$PWD/deploy/gate/tinysesam.toml")" == "password -" ]] || fail "deploy/gate/tinysesam.toml does not load as local accounts only"
[[ "$(check_config "$work/mixed.toml")" == "password oidc" ]] || fail "deploy/gate/tinysesam.toml with its provider block does not load as mixed"
[[ "$(check_config "$work/provider.toml")" == "- oidc" ]] || fail "deploy/gate/tinysesam.toml does not load with the provider only"
echo "  ✓ all three load"

# Everything as in the file, except what would meet an installation or a parallel run: the ports on loopback, the
# provider block switched on against the made-up provider, the account API of UnderDoc on with this run's key, a label.
cat >"$work/run.yml" <<EOF
services:
  tinysesam:
    labels: ["underdoc.test=$run"]
    environment:
      TINYSESAM_OIDC_ISSUER: http://idp:9000
    volumes: !override
      - $work/mixed.toml:/etc/tinysesam.toml:ro
      - tinysesam:/data
      - $work/gate-secrets:/run/tinysesam:ro
  caddy:
    labels: ["underdoc.test=$run"]
    ports: !override ["127.0.0.1::443"]
  underdoc:
    labels: ["underdoc.test=$run"]
    environment:
      UNDERDOC_GATE_URL: https://$TS_AUTH_HOST
      UNDERDOC_GATE_SERVICE_KEY_FILE: /run/underdoc/gate-service.key
      UNDERDOC_ACCOUNTS_ROLES: underdoc-user
      UNDERDOC_APPROVALS: "on"
      UNDERDOC_GATE_PERMISSIONS: "on"
      UNDERDOC_SECRET_KEY_FILE: /run/underdoc/secret-key
      SSL_CERT_FILE: /run/underdoc/gate-ca.crt
    volumes: !override
      - $work/folder:/data:ro
      - underdoc-store:/var/lib/underdoc
      - $work/out:/run/underdoc:ro
  postgres:
    labels: ["underdoc.test=$run"]
    volumes: !override
      - postgres:/var/lib/postgresql
      - $work/postgres:/run/postgres:ro
      - $PWD/deploy/gate/postgres-init:/docker-entrypoint-initdb.d:ro
  idp:
    image: $gate_image
    labels: ["underdoc.test=$run"]
    read_only: true
    cap_drop: [ALL]
    security_opt: ["no-new-privileges:true"]
    tmpfs: [/tmp]
    entrypoint: ["python", "-I", "/gate/idp.py"]
    environment:
      IDP_CLIENT_SECRET: \${UNDERDOC_OIDC_CLIENT_SECRET:?}
    healthcheck:
      disable: true
    volumes:
      - $PWD/scripts/gate:/gate:ro
    ports: ["127.0.0.1::9000"]
    networks: [gate]
EOF

compose() { docker compose -p "$run" --env-file "$work/empty.env" -f deploy/gate/compose.yml -f "$work/run.yml" "$@"; }
logs() { compose logs --no-color --tail 30 "$@" >&2 || true; }
cleanup() {
    compose down -v --remove-orphans --timeout 5 >/dev/null 2>&1 || true
    docker image rm -f "$run-underdoc" >/dev/null 2>&1 || true
    rm -rf "$work"
}
trap cleanup EXIT

echo "▸ UnderDoc built from this checkout"
compose build --quiet underdoc >/dev/null || fail "UnderDoc does not build"

echo "▸ the gate's people, made once on its volume (scripts/gate/seed.py)"
compose run --rm --no-deps -T -v "$PWD/scripts/gate:/gate:ro" -v "$work/out:/out" -e GATE_OUT=/out \
    --entrypoint python tinysesam -I /gate/seed.py >/dev/null 2>"$work/seed.log" || { cat "$work/seed.log" >&2; fail "the gate's people are not made"; }
[[ -s "$work/out/gate.json" && -s "$work/out/gate-service.key" ]] || fail "seed.py wrote no facts"

echo "▸ the gate, its Caddy, the provider and PostgreSQL"
compose up -d --wait --wait-timeout 180 tinysesam caddy idp postgres >"$work/up.log" 2>&1 || { cat "$work/up.log" >&2; logs tinysesam caddy idp; fail "the gate does not start"; }
cert="/data/caddy/certificates/local/$TS_AUTH_HOST/$TS_AUTH_HOST.crt"
for _ in $(seq 1 60); do
    compose exec -T caddy test -s "$cert" && break
    sleep 1
done
# As docs/sign-in.md says for TS_TLS=internal: the root of Caddy's CA goes next to the key, for UnderDoc to trust.
compose exec -T caddy cat /data/caddy/pki/authorities/local/root.crt >"$work/root.crt" || { logs caddy; fail "Caddy made no CA"; }
install -m 0644 "$work/root.crt" "$work/out/gate-ca.crt"

echo "▸ UnderDoc behind it, with the gate's account API and approvals"
compose up -d --wait --wait-timeout 120 underdoc >"$work/up.log" 2>&1 || { cat "$work/up.log" >&2; logs underdoc; fail "UnderDoc does not start behind its gate"; }
port="$(compose port caddy 443 | sed 's/.*://')"
idp_port="$(compose port idp 9000 | sed 's/.*://')"

export UNDERDOC_TEST_GATE_CA="$work/root.crt" UNDERDOC_TEST_GATE_CONNECT="127.0.0.1:$port"
export UNDERDOC_TEST_IDP_CONNECT="127.0.0.1:$idp_port" UNDERDOC_TEST_GATE_FACTS="$work/out/gate.json"
export UNDERDOC_TEST_GATE_URL="https://$TS_AUTH_HOST" UNDERDOC_TEST_GATE_RETURN="https://$TS_APP_HOST/approvals/return"
# UnderDoc beside Caddy, as anything on this machine reaches it: through the bridge, from the edge network's gateway.
underdoc_ip="$(docker inspect -f '{{with index .NetworkSettings.Networks "'"$run"'_edge"}}{{.IPAddress}}{{end}}' "$(compose ps -q underdoc)")"
[[ -n "$underdoc_ip" ]] || fail "UnderDoc has no address in the edge network"
export UNDERDOC_TEST_DIRECT="http://$underdoc_ip:8080"
go test -count=1 -tags gate -run '^TestTheBuiltInGate' -v ./internal/account/ || { logs tinysesam underdoc; fail "UnderDoc behind its own gate does not sign in as it should"; }
go test -count=1 -tags gate -run '^Test.*RealGate$' -v ./internal/gateapi/ || { logs tinysesam; fail "the gate's account API or its approvals do not answer as UnderDoc expects"; }

echo "▸ signed mode alone: UnderDoc without Caddy's address, the gate's identity tokens straight at it (T-117)"
# Nothing but the signature stands between this machine and an administrator: the attacks of the review of T-39 come
# beside Caddy, with a token the gate signed for another host, an expired one and headers changed beside a valid one.
printf '%s\n' 'services:' '  underdoc:' '    environment:' '      UNDERDOC_GATE_PROXIES: ""' >"$work/signed.yml"
compose -f "$work/signed.yml" up -d --wait --wait-timeout 120 underdoc >"$work/up.log" 2>&1 || { cat "$work/up.log" >&2; logs underdoc; fail "UnderDoc without Caddy's address does not start"; }
underdoc_ip="$(docker inspect -f '{{with index .NetworkSettings.Networks "'"$run"'_edge"}}{{.IPAddress}}{{end}}' "$(compose ps -q underdoc)")"
[[ -n "$underdoc_ip" ]] || fail "UnderDoc has no address in the edge network"
export UNDERDOC_TEST_DIRECT="http://$underdoc_ip:8080" UNDERDOC_TEST_GATE_IDENTITY="$work/out/identity.json"
# The tokens live for a minute: signed right before the test, with the gate's own identity key.
compose run --rm --no-deps -T -v "$PWD/scripts/gate:/gate:ro" -v "$work/out:/out" -e GATE_OUT=/out -e GATE_APP_HOST="$TS_APP_HOST" \
    --entrypoint python tinysesam -I /gate/mint_identity.py >/dev/null 2>"$work/mint.log" || { cat "$work/mint.log" >&2; fail "the gate signs no identity tokens"; }
go test -count=1 -tags gate -run '^TestSignedIdentityOfTheBuiltInGate$' -v ./internal/account/ | tee "$work/signed.log" || { logs underdoc; fail "UnderDoc in signed mode believes what the gate did not sign"; }
grep -q '^=== RUN   TestSignedIdentityOfTheBuiltInGate$' "$work/signed.log" || fail "TestSignedIdentityOfTheBuiltInGate did not run"

echo "▸ a role of the allowlist that makes administrators stops UnderDoc's start (T-131)"
# UnderDoc started above with underdoc-user on its allowlist, which carries nothing of the administrators. Now the gate
# gives it underdoc.administer, as an operator could in the panel, and UnderDoc started anew refuses to.
compose run --rm --no-deps -T --entrypoint python tinysesam -I -c 'from tinysesam import TinySesam
from tinysesam.gateway import config_from_env
with TinySesam(config_from_env()) as gate:
    gate.grant_permission("underdoc-user", "underdoc.administer", app="underdoc")' >/dev/null 2>"$work/grant.log" || { cat "$work/grant.log" >&2; fail "the gate does not grant the permission"; }
# Before UnderDoc is started anew: the running one refuses the next invitation at the real gate (T-158, T-173).
go test -count=1 -tags gate -run '^TestRefusedInvitationAtTheBuiltInGate$' -v ./internal/account/ | tee "$work/invite.log" || { logs tinysesam underdoc; fail "UnderDoc invites with a role that the gate has made an administrator's since its start"; }
grep -q '^=== RUN   TestRefusedInvitationAtTheBuiltInGate$' "$work/invite.log" || fail "TestRefusedInvitationAtTheBuiltInGate did not run"
if timeout 90 docker compose -p "$run" --env-file "$work/empty.env" -f deploy/gate/compose.yml -f "$work/run.yml" \
    run --rm --no-deps -T underdoc >"$work/refused.log" 2>&1; then
    fail "UnderDoc starts with a role of administrators on its allowlist"
fi
grep -q 'UNDERDOC_ACCOUNTS_ROLES: underdoc-user carries a permission of administrators' "$work/refused.log" || { tail -5 "$work/refused.log" >&2; fail "UnderDoc's start does not refuse the role of administrators on its allowlist"; }
echo "  ✓ refused"

echo "▸ many tenants: the same stack again, from fresh volumes, with the gate's [tenants] and UNDERDOC_TENANTS=many"
compose down -v --remove-orphans --timeout 5 >/dev/null 2>&1 || fail "the stack of one tenant does not go"
# deploy/gate/tinysesam.toml as it is, with the table [tenants] of TinySesam's template for tenants
# (deploy/quickstart/tenants.toml of TinySesam, v0.40.0; docs/tenants.md#with-the-built-in-gate).
{ cat deploy/gate/tinysesam.toml; printf '\n%s\n' '[tenants]' 'hoster_db = "/data/hoster.db"' 'directory = "/data/tenants"' \
    'hoster_host = "hoster.example.com"'; } >"$work/tenants.toml"
# Caddy serves the sign-in host of every tenant beside the gate's own, and every workspace beside UnderDoc's host: the
# Caddyfile as it is, with more than one site address in its two host names (docs/tenants.md).
cat >"$work/many.yml" <<EOF
services:
  tinysesam:
    labels: ["underdoc.test=$run"]
    volumes: !override
      - $work/tenants.toml:/etc/tinysesam.toml:ro
      - tinysesam:/data
  caddy:
    labels: ["underdoc.test=$run"]
    ports: !override ["127.0.0.1::443"]
    environment:
      TS_AUTH_HOST: "$TS_AUTH_HOST, https://hoster.example.com, https://*.auth.example.com"
      TS_APP_HOST: "$TS_APP_HOST, https://*.wiki.example.com"
  underdoc:
    labels: ["underdoc.test=$run"]
    environment:
      UNDERDOC_TENANTS: many
      UNDERDOC_TENANT_DOMAIN: $TS_APP_HOST
      UNDERDOC_SECRET_KEY_FILE: /run/underdoc/secret-key
      # Signed mode of many tenants (T-117): main's issuer from compose.yml, each tenant's at its sign-in host, the
      # audience each host.
      UNDERDOC_GATE_TENANT_ISSUER: "https://{tenant}.auth.example.com"
      UNDERDOC_GATE_HOSTER_ISSUER: https://hoster.example.com
      UNDERDOC_GATE_AUDIENCE: ""
      SSL_CERT_FILE: /run/underdoc/gate-ca.crt
    volumes: !override
      - $work/folder:/data:ro
      - underdoc-store:/var/lib/underdoc
      - $work/out:/run/underdoc:ro
  postgres:
    labels: ["underdoc.test=$run"]
    volumes: !override
      - postgres:/var/lib/postgresql
      - $work/postgres:/run/postgres:ro
      - $PWD/deploy/gate/postgres-init:/docker-entrypoint-initdb.d:ro
EOF
many() { docker compose -p "$run" --env-file "$work/empty.env" -f deploy/gate/compose.yml -f "$work/many.yml" "$@"; }
logs() { many logs --no-color --tail 30 "$@" >&2 || true; }

echo "▸ the gate's tenants and their people, made once on its volume (scripts/gate/seed_tenants.py)"
many run --rm --no-deps -T -v "$PWD/scripts/gate:/gate:ro" -v "$work/out:/out" -e GATE_OUT=/out \
    --entrypoint python tinysesam -I /gate/seed_tenants.py >/dev/null 2>"$work/seed.log" || { cat "$work/seed.log" >&2; fail "the gate's tenants are not made"; }
[[ -s "$work/out/tenants.json" ]] || fail "seed_tenants.py wrote no facts"

echo "▸ the gate with its tenants, its Caddy and PostgreSQL"
many up -d --wait --wait-timeout 180 tinysesam caddy postgres >"$work/up.log" 2>&1 || { cat "$work/up.log" >&2; logs tinysesam caddy; fail "the gate of many tenants does not start"; }
# A fresh volume is a fresh CA: its root and the certificates of the wildcards are taken anew.
for name in "$TS_AUTH_HOST" "wildcard_.auth.example.com" "wildcard_.wiki.example.com"; do
    for _ in $(seq 1 60); do
        many exec -T caddy test -s "/data/caddy/certificates/local/$name/$name.crt" && break
        sleep 1
    done
done
many exec -T caddy cat /data/caddy/pki/authorities/local/root.crt >"$work/root.crt" || { logs caddy; fail "Caddy made no CA"; }
install -m 0644 "$work/root.crt" "$work/out/gate-ca.crt"

echo "▸ UnderDoc's tenants: acme and globex, and crossed, whose host the gate gives to acme"
for t in acme globex crossed; do
    many run --rm --no-deps -T --entrypoint /underdoc underdoc tenant add "$t" "${t^}" >/dev/null 2>"$work/tenant.log" || { cat "$work/tenant.log" >&2; fail "UnderDoc's tenant $t is not made"; }
done
many up -d --wait --wait-timeout 120 underdoc >"$work/up.log" 2>&1 || { cat "$work/up.log" >&2; logs underdoc; fail "UnderDoc of many tenants does not start behind its gate"; }
port="$(many port caddy 443 | sed 's/.*://')"
export UNDERDOC_TEST_GATE_CA="$work/root.crt" UNDERDOC_TEST_GATE_CONNECT="127.0.0.1:$port" UNDERDOC_TEST_GATE_TENANTS="$work/out/tenants.json"
underdoc_ip="$(docker inspect -f '{{with index .NetworkSettings.Networks "'"$run"'_edge"}}{{.IPAddress}}{{end}}' "$(many ps -q underdoc)")"
[[ -n "$underdoc_ip" ]] || fail "UnderDoc has no address in the edge network"
export UNDERDOC_TEST_DIRECT="http://$underdoc_ip:8080"
go test -count=1 -tags gate -run '^TestTenantsOfTheBuiltInGate' -v ./internal/account/ | tee "$work/tenants.log" || { logs tinysesam underdoc; fail "the tenants of UnderDoc behind its own gate are not kept apart as they should"; }
# A -run that matches nothing ends with 0: both tests must have run.
for name in KeepThemApart RefuseAnotherTenant; do
    grep -q "^=== RUN   TestTenantsOfTheBuiltInGate$name\$" "$work/tenants.log" || fail "TestTenantsOfTheBuiltInGate$name did not run"
done

printf '✓ UnderDoc with its own gate works\n'
