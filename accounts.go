package main

import (
	"log/slog"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// accounts collects every account of the configuration at the same time.
type accounts []*collector

func newAccounts(config *Config, fresh, timeout time.Duration, log *slog.Logger) accounts {
	all := accounts{}
	for name, account := range config.Accounts {
		all = append(all, &collector{name: name, account: account, fresh: fresh, timeout: timeout, log: log})
	}
	return all
}

func (a accounts) Describe(descriptions chan<- *prometheus.Desc) { a[0].Describe(descriptions) }

func (a accounts) Collect(metrics chan<- prometheus.Metric) {
	var group sync.WaitGroup
	for _, one := range a {
		group.Add(1)
		go func() {
			defer group.Done()
			one.Collect(metrics)
		}()
	}
	group.Wait()
}
