// Command cpanel_exporter tells Prometheus how full cPanel hosting accounts are and when their SSL certificates end.
//
// It asks cPanel's own API with an API token of each account, so it needs no root, no WHM and nothing on the server.
package main

import (
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/alecthomas/kingpin/v2"
	"github.com/prometheus/client_golang/prometheus"
	versioncollector "github.com/prometheus/client_golang/prometheus/collectors/version"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/prometheus/common/promslog"
	"github.com/prometheus/common/promslog/flag"
	"github.com/prometheus/common/version"
	"github.com/prometheus/exporter-toolkit/web"
	"github.com/prometheus/exporter-toolkit/web/kingpinflag"
)

const release = "1.0.0"

func main() {
	var (
		configFile = kingpin.Flag("config.file", "The file that names the accounts.").Default("cpanel_exporter.yml").String()
		checkOnly  = kingpin.Flag("config.check", "Read the file, say whether it is right, and leave.").Bool()
		fresh      = kingpin.Flag("cpanel.interval", "How long an answer of cPanel is used again before asking anew.").Default("5m").Duration()
		timeout    = kingpin.Flag("cpanel.timeout", "How long cPanel may take to answer all questions about one account.").Default("25s").Duration()
		path       = kingpin.Flag("web.telemetry-path", "The path of the metrics.").Default("/metrics").String()
		webFlags   = kingpinflag.AddFlags(kingpin.CommandLine, ":10083")
		logConfig  = &promslog.Config{}
	)
	flag.AddFlags(kingpin.CommandLine, logConfig)
	version.Version = release
	kingpin.Version(version.Print("cpanel_exporter"))
	kingpin.HelpFlag.Short('h')
	kingpin.Parse()
	log := promslog.New(logConfig)

	config, err := LoadConfig(*configFile)
	if err != nil {
		log.Error("Cannot read the configuration", "err", err)
		os.Exit(1)
	}
	if *checkOnly {
		fmt.Printf("%s is right: %d accounts\n", *configFile, len(config.Accounts))
		return
	}

	registry := prometheus.NewRegistry()
	registry.MustRegister(versioncollector.NewCollector("cpanel_exporter"))
	registry.MustRegister(newAccounts(config, *fresh, *timeout, log))

	http.Handle(*path, promhttp.HandlerFor(registry, promhttp.HandlerOpts{ErrorHandling: promhttp.ContinueOnError}))
	landing, err := web.NewLandingPage(web.LandingConfig{
		Name:        "cPanel exporter",
		Description: "Disk, files, bandwidth, mailboxes and SSL certificates of cPanel hosting accounts",
		Version:     version.Info(),
		Links:       []web.LandingLinks{{Address: *path, Text: "Metrics"}, {Address: "https://github.com/arabyhost/cpanel_exporter", Text: "Documentation"}},
	})
	if err != nil {
		log.Error("Cannot make the first page", "err", err)
		os.Exit(1)
	}
	http.Handle("/", landing)
	log.Info("Starting", "version", release, "accounts", len(config.Accounts))
	server := &http.Server{ReadHeaderTimeout: 10 * time.Second}
	if err := web.ListenAndServe(server, webFlags, log); err != nil {
		log.Error("Cannot serve", "err", err)
		os.Exit(1)
	}
}
