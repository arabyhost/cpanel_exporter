#!/usr/bin/env bash
# The chart on a real cluster.
#   tests/kubernetes.sh <image, already loaded into the cluster>
set -euo pipefail
image=$1
helm lint chart --set accounts.shop.host=a.example.com,accounts.shop.user=shop
if helm template x chart > /dev/null 2>&1; then echo 'A chart without accounts should say so'; exit 1; fi
helm template x chart --set accounts.shop.host=a.example.com,accounts.shop.user=shop,serviceMonitor.enabled=true,serviceMonitor.labels.release=prometheus | grep -A9 'kind: ServiceMonitor'
kubectl create secret generic cpanel-tokens --from-literal=shop=TESTTOKEN
helm install shop chart --wait --timeout 90s --set image.repository="${image%:*}",image.tag="${image##*:}",image.pullPolicy=Never \
  --set accounts.shop.host=cpanel.invalid,accounts.shop.user=demo || { kubectl describe pods; kubectl logs deploy/shop-cpanel-exporter; exit 1; }
kubectl port-forward svc/shop-cpanel-exporter 10083 > /dev/null & trap 'kill $!' EXIT; sleep 3
curl -fsS http://localhost:10083/metrics | grep '^cpanel_up{account="shop"} 0'
echo 'All good.'
