package main

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

func desc(name, help string, labels ...string) *prometheus.Desc {
	return prometheus.NewDesc("cpanel_"+name, help, append([]string{"account"}, labels...), nil)
}

var (
	upDesc       = desc("up", "Whether cPanel answered with this account's token.")
	timeDesc     = desc("scrape_timestamp_seconds", "When cPanel was last asked about this account.")
	durationDesc = desc("scrape_duration_seconds", "How long cPanel took to answer all questions about this account.")
	successDesc  = desc("collector_success", "Whether cPanel answered this question. A plan may not have every feature.", "collector")

	mailboxUsed  = desc("mailbox_used_bytes", "Space used by a mailbox.", "mailbox")
	mailboxLimit = desc("mailbox_limit_bytes", "Quota of a mailbox. Absent when it has none.", "mailbox")
	certNotAfter = desc("certificate_not_after_timestamp_seconds", "End date of the SSL certificate of a domain.", "domain")
	certOwn      = desc("certificate_self_signed", "Whether browsers warn about the certificate because it is self-signed.", "domain")
)

// pair is a figure and its limit.
type pair struct{ used, limit *prometheus.Desc }

func usage(name, unit, what string) pair {
	return pair{
		desc(name+"_used"+unit, what+"."),
		desc(name+"_limit"+unit, "Limit of: "+what+". Absent when the plan has none."),
	}
}

// What cPanel's ResourceUsage::get_usages calls each figure, and what it is called here.
var usages = map[string]pair{
	"disk_usage":           usage("disk", "_bytes", "Disk space of the account, with mail and databases"),
	"cachedmysqldiskusage": usage("database_disk", "_bytes", "Disk space of the databases"),
	"bandwidth":            usage("bandwidth", "_bytes", "Traffic of the current month"),
	"email_accounts":       usage("mailboxes", "", "Number of mailboxes"),
	"mysql_databases":      usage("databases", "", "Number of databases"),
	"addon_domains":        usage("addon_domains", "", "Number of addon domains"),
	"lvememphy":            usage("memory", "_bytes", "Memory of the account's processes, on servers with CloudLinux"),
	"lvenproc":             usage("processes", "", "Number of processes, on servers with CloudLinux"),
	"lveep":                usage("entry_processes", "", "Requests being answered at the same moment, on servers with CloudLinux"),
}

var files = usage("files", "", "Number of files and folders (inodes)")

// collector answers Prometheus from memory while the last answers of cPanel are fresh.
type collector struct {
	name    string
	account *Account
	fresh   time.Duration
	timeout time.Duration
	log     *slog.Logger

	lock    sync.Mutex
	asked   time.Time
	metrics []prometheus.Metric
}

func (c *collector) Describe(descriptions chan<- *prometheus.Desc) {
	for _, d := range []*prometheus.Desc{upDesc, timeDesc, durationDesc, successDesc, mailboxUsed, mailboxLimit, certNotAfter, certOwn, files.used, files.limit} {
		descriptions <- d
	}
	for _, p := range usages {
		descriptions <- p.used
		descriptions <- p.limit
	}
}

func (c *collector) Collect(metrics chan<- prometheus.Metric) {
	c.lock.Lock()
	defer c.lock.Unlock()
	if c.asked.IsZero() || time.Since(c.asked) >= c.fresh {
		c.metrics = c.metrics[:0]
		c.asked = time.Now()
		up := c.ask()
		c.gauge(upDesc, up)
		c.gauge(timeDesc, float64(c.asked.Unix()))
		c.gauge(durationDesc, time.Since(c.asked).Seconds())
	}
	for _, metric := range c.metrics {
		metrics <- metric
	}
}

func (c *collector) gauge(d *prometheus.Desc, value float64, labels ...string) {
	c.metrics = append(c.metrics, prometheus.MustNewConstMetric(d, prometheus.GaugeValue, value, append([]string{c.name}, labels...)...))
}

func (c *collector) pair(p pair, used, limit Number) {
	c.gauge(p.used, float64(used))
	if limit > 0 {
		c.gauge(p.limit, float64(limit))
	}
}

// ask puts the questions one after the other, and stops when the account itself cannot be read:
// more refused requests would only make the server's firewall block this address.
func (c *collector) ask() float64 {
	ctx, cancel := context.WithTimeout(context.Background(), c.timeout)
	defer cancel()
	cpanel, err := newClient(c.account, c.timeout)
	if err != nil {
		c.log.Error("Cannot ask cPanel", "account", c.name, "err", err)
		return 0
	}
	defer cpanel.close()

	for _, question := range []struct {
		name string
		ask  func(context.Context, *client) error
	}{
		{"usage", c.usage}, {"files", c.files}, {"mailboxes", c.mailboxes}, {"certificates", c.certificates},
	} {
		err := question.ask(ctx, cpanel)
		success := 1.0
		if err != nil {
			success = 0
			c.log.Warn("No answer from cPanel", "account", c.name, "collector", question.name, "err", err)
		}
		if errors.Is(err, errAccount) {
			return 0
		}
		c.gauge(successDesc, success, question.name)
	}
	return 1
}

func (c *collector) usage(ctx context.Context, cpanel *client) error {
	var rows resourceUsage
	if err := cpanel.ask(ctx, "ResourceUsage/get_usages", &rows); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, row := range rows {
		if p, known := usages[row.ID]; known && !seen[row.ID] {
			seen[row.ID] = true
			c.pair(p, row.Usage, row.Maximum)
		}
	}
	return nil
}

func (c *collector) files(ctx context.Context, cpanel *client) error {
	var quota quotaInfo
	if err := cpanel.ask(ctx, "Quota/get_quota_info", &quota); err != nil {
		return err
	}
	c.pair(files, quota.InodesUsed, quota.InodeLimit)
	return nil
}

func (c *collector) mailboxes(ctx context.Context, cpanel *client) error {
	var boxes mailboxes
	if err := cpanel.ask(ctx, "Email/list_pops_with_disk", &boxes); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, box := range boxes {
		if box.Email == "" || seen[box.Email] || c.account.Ignored(box.Email) {
			continue
		}
		seen[box.Email] = true
		c.gauge(mailboxUsed, float64(box.Used), box.Email)
		if box.Quota > 0 {
			c.gauge(mailboxLimit, float64(box.Quota), box.Email)
		}
	}
	return nil
}

func (c *collector) certificates(ctx context.Context, cpanel *client) error {
	var hosts installedHosts
	if err := cpanel.ask(ctx, "SSL/installed_hosts", &hosts); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, host := range hosts {
		if host.ServerName == "" || host.Certificate.NotAfter == 0 || seen[host.ServerName] || c.account.Ignored(host.ServerName) {
			continue
		}
		seen[host.ServerName] = true
		c.gauge(certNotAfter, float64(host.Certificate.NotAfter), host.ServerName)
		c.gauge(certOwn, float64(host.Certificate.SelfSigned), host.ServerName)
	}
	return nil
}
