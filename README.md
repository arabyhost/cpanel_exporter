# cPanel exporter

[![Tests](https://github.com/arabyhost/cpanel_exporter/actions/workflows/tests.yml/badge.svg)](https://github.com/arabyhost/cpanel_exporter/actions/workflows/tests.yml) [![Go Reference](https://pkg.go.dev/badge/github.com/arabyhost/cpanel_exporter.svg)](https://pkg.go.dev/github.com/arabyhost/cpanel_exporter)

A [Prometheus](https://prometheus.io/) exporter that tells how full your cPanel hosting accounts are and when their SSL certificates end: disk space, number of files, bandwidth, mailboxes, databases, memory and certificates.

It asks cPanel's own API with an API token of each account. **No root, no WHM and nothing to install on the hosting server**, so it works with shared hosting from any company that runs cPanel, and one exporter watches all of your accounts.

![The Grafana dashboard: accounts, disk space, files, bandwidth, certificates and mailboxes](grafana/dashboard.png)

## Run it

**1. The token.** In each cPanel open *Security → Manage API Tokens* and create one. A token opens the whole account, so give it an expiry date and keep the file readable by the exporter only. The exporter itself only reads.

**2. The accounts.** Write `cpanel_exporter.yml`:

```yaml
accounts:
  shop:
    host: server.example.com   # the name in the address of your cPanel; the port is 2083
    user: shop                 # the cPanel username
    token_file: /etc/cpanel_exporter/shop.token
```

`token_env` takes the token from an environment variable instead, `ignore: '^dev[.]'` leaves out domains and mailboxes by pattern, and `ca_file` trusts a certificate authority of your own.

**3. The exporter.** It listens on port 10083.

```
docker run -d -p 10083:10083 -v /etc/cpanel_exporter:/etc/cpanel_exporter:ro ghcr.io/arabyhost/cpanel_exporter:1
```

The container runs as the user 65532, which must be able to read the token files. Or take a [ready program](https://github.com/arabyhost/cpanel_exporter/releases/latest) for Linux, macOS or Windows, or build it with `go install github.com/arabyhost/cpanel_exporter@latest`.

On Kubernetes, with the Prometheus Operator if you like ([values](chart/README.md)):

```
helm install cpanel-exporter oci://ghcr.io/arabyhost/charts/cpanel-exporter -f values.yaml
```

**4. Prometheus.** Add the job:

```yaml
scrape_configs:
  - job_name: cpanel
    scrape_timeout: 30s
    static_configs:
      - targets: ['localhost:10083']
```

You can scrape as often as you like. The exporter asks cPanel at most every five minutes and answers from memory in between, because cPanel's figures change slowly and a server's firewall may take many logins for an attack. For the same reason it stops at the first refusal when a token is wrong.

## Alerts and dashboard

- [`prometheus/alerts.yml`](prometheus/alerts.yml): seven rules, with [tests](prometheus/alerts_test.yml). Disk almost full, disk full within a week at this pace, files, bandwidth, mailboxes, a certificate that did not renew, and an account that does not answer.
- [`grafana/dashboard.json`](grafana/dashboard.json): import it in Grafana under *Dashboards → New → Import*.

[What each number means, and what to do when it is too high](https://arabyhost.com/en/guides/monitor-cpanel-account/).

## Metrics

Every metric has the label `account`. Those with a limit come in pairs, `…_used` and `…_limit`; the limit is absent when the plan has none.

| Metric | |
|---|---|
| `cpanel_disk_used_bytes`, `cpanel_disk_limit_bytes` | Disk space, with mail and databases |
| `cpanel_database_disk_used_bytes`, `…_limit_bytes` | Disk space of the databases |
| `cpanel_files_used`, `cpanel_files_limit` | Files and folders (inodes) |
| `cpanel_bandwidth_used_bytes`, `…_limit_bytes` | Traffic of the current month |
| `cpanel_mailbox_used_bytes`, `…_limit_bytes` | For each `mailbox` |
| `cpanel_mailboxes_used`, `cpanel_databases_used`, `cpanel_addon_domains_used`, `…_limit` | How many there are |
| `cpanel_memory_used_bytes`, `cpanel_processes_used`, `cpanel_entry_processes_used`, `…_limit` | On servers with CloudLinux |
| `cpanel_certificate_not_after_timestamp_seconds` | End date of the certificate, for each `domain` |
| `cpanel_certificate_self_signed` | 1 when browsers warn about it, for each `domain` |
| `cpanel_up` | 0 when the token was refused or the server did not answer |
| `cpanel_collector_success` | 0 for a question this plan does not answer, such as `certificates` without the SSL feature |
| `cpanel_scrape_duration_seconds`, `cpanel_scrape_timestamp_seconds` | The last time cPanel was asked |

## Options

| Flag | Default | |
|---|---|---|
| `--config.file` | `cpanel_exporter.yml` | The accounts |
| `--config.check` | | Read the file, say whether it is right, and leave |
| `--cpanel.interval` | `5m` | How long an answer of cPanel is used again |
| `--cpanel.timeout` | `25s` | How long cPanel may take for one account |
| `--web.listen-address` | `:10083` | |
| `--web.config.file` | | [TLS and passwords](https://github.com/prometheus/exporter-toolkit/blob/master/docs/web-configuration.md) for the exporter's own page |

## Not using Prometheus?

[check_cpanel](https://github.com/arabyhost/check_cpanel) asks the same questions for Checkmk, Icinga, Nagios and Naemon, and [zabbix-cpanel](https://github.com/arabyhost/zabbix-cpanel) is the same for Zabbix.

Made by [ArabyHost](https://arabyhost.com/en/), an Arabic-first web host in Cairo. License: Apache 2.0.
