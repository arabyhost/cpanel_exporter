# cPanel exporter

Tells Prometheus how full your [cPanel](https://cpanel.net/) hosting accounts are and when their SSL certificates end: disk space, number of files, bandwidth, mailboxes, databases and certificates.

It asks cPanel's own API with an API token of each account. No root, no WHM and nothing to install on the hosting server, so it works with shared hosting from any company that runs cPanel.

## Install

Make a token in each cPanel under *Security → Manage API Tokens*, and put them in one Secret with the account's name as the key:

```
kubectl create secret generic cpanel-tokens --from-literal=shop=YOUR-TOKEN
```

Name the accounts in `values.yaml`:

```yaml
accounts:
  shop:
    host: server.example.com   # the name in the address of your cPanel
    user: shop
serviceMonitor:
  enabled: true                # with the Prometheus Operator
```

```
helm install cpanel-exporter oci://ghcr.io/arabyhost/charts/cpanel-exporter -f values.yaml
```

## Values

| Key | Default | |
|---|---|---|
| `accounts` | `{}` | `host`, `user` and an optional `ignore` pattern for each account |
| `tokenSecret` | `cpanel-tokens` | The Secret with one token for each account |
| `interval` | `5m` | How long an answer of cPanel is used again |
| `serviceMonitor.enabled` | `false` | For the Prometheus Operator |
| `serviceMonitor.labels` | `{}` | Labels your Prometheus selects by |
| `service.port` | `10083` | |
| `resources` | 10m CPU, 24 to 64 MB | |

The container runs as an ordinary user with a read-only file system and no capabilities.

[What each number means and good alert levels](https://arabyhost.com/en/guides/monitor-cpanel-account/) · [Metrics, alert rules and Grafana dashboard](https://github.com/arabyhost/cpanel_exporter)

Made by [ArabyHost](https://arabyhost.com/en/), an Arabic-first web host.
