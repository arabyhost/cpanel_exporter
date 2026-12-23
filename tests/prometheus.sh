#!/usr/bin/env bash
# The image, a stand-in for cPanel and a real Prometheus with the alert rules, as somebody would run them.
#   tests/prometheus.sh <image>
set -euo pipefail
image=$1; work=$(mktemp -d); chmod 755 "$work"
go build -o "$work/standin" ./tests
"$work/standin" 0.0.0.0:2083 "$work" 2> "$work/asked" &
trap 'kill $! ; docker rm -f exporter prometheus > /dev/null 2>&1 || true' EXIT
printf 'TESTTOKEN\n' > "$work/token"
cat > "$work/cpanel_exporter.yml" <<Y
accounts:
  shop: {host: host.docker.internal, user: demo, token_file: /etc/cpanel_exporter/token, ca_file: /etc/cpanel_exporter/ca.pem}
  gone: {host: host.docker.internal, user: demo, token_env: WRONG, ca_file: /etc/cpanel_exporter/ca.pem}
Y
cat > "$work/prometheus.yml" <<Y
global: {evaluation_interval: 2s}
rule_files: [alerts.yml]
scrape_configs:
  - {job_name: cpanel, scrape_interval: 2s, scrape_timeout: 2s, static_configs: [{targets: ['host.docker.internal:10083']}]}
Y
cp prometheus/alerts.yml "$work/"
run() { docker run -d --add-host host.docker.internal:host-gateway "$@" > /dev/null; }
run --name exporter -p 10083:10083 -e WRONG=other --read-only -v "$work:/etc/cpanel_exporter:ro" "$image"
run --name prometheus -p 9090:9090 -v "$work:/etc/prometheus:ro" prom/prometheus

query() { curl -fsS http://localhost:9090/api/v1/query --data-urlencode "query=$1" | jq -r '.data.result[] | .metric.account + " " + .value[1]' | sort | paste -sd' '; }
for _ in $(seq 40); do [ -n "$(query cpanel_up 2> /dev/null)" ] && break; sleep 1; done
expect() { got=$(query "$1"); [ "$got" = "$2" ] || { echo "$1 gives '$got', want '$2'"; docker logs exporter; exit 1; }; echo "$1: $got"; }
expect 'cpanel_up' 'gone 0 shop 1'
expect 'cpanel_disk_used_bytes / cpanel_disk_limit_bytes' 'shop 0.25'
expect 'cpanel_files_used' 'shop 12535'
expect 'count by (account) (cpanel_certificate_not_after_timestamp_seconds)' 'shop 2'
sleep 5
expect 'ALERTS{alertname="CpanelAccountUnreachable"}' 'gone 1'

# Scraped every two seconds, and still cPanel was asked once: four questions for one account, one refusal for the other.
[ "$(wc -l < "$work/asked")" = 5 ] || { cat "$work/asked"; exit 1; }
if docker logs exporter 2>&1 | grep -q TESTTOKEN; then echo 'The token is in the log'; exit 1; fi
# shellcheck disable=SC2016 # $account is Grafana's
jq -r '.panels[].targets[].expr' grafana/dashboard.json | sed 's/\$account/.*/g' | while read -r expr; do
  query "$expr" > /dev/null || { echo "The dashboard asks something Prometheus does not understand: $expr"; exit 1; }
done
echo 'All good.'
