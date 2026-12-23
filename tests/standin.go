// Command standin answers like the API of cPanel, with the files of testdata, for tests with a real Prometheus.
//
//	go run ./tests <address:port> <folder for the certificate>
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	address, folder := os.Args[1], os.Args[2]
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	check(err)
	names := []string{"localhost", "host.docker.internal", "cpanel"}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "cpanel"}, DNSNames: names, IPAddresses: []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(48 * time.Hour), IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	check(err)
	private, err := x509.MarshalECPrivateKey(key)
	check(err)
	write := func(name, kind string, content []byte) string {
		path := filepath.Join(folder, name)
		check(os.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: kind, Bytes: content}), 0o644))
		return path
	}
	files := map[string]string{
		"ResourceUsage/get_usages": "usage.json", "Quota/get_quota_info": "quota.json",
		"Email/list_pops_with_disk": "mailboxes.json", "SSL/installed_hosts": "certificates.json",
	}
	log.Fatal(http.ListenAndServeTLS(address, write("ca.pem", "CERTIFICATE", certificate), write("key.pem", "EC PRIVATE KEY", private),
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			log.Println(r.Method, r.URL.Path)
			if r.Header.Get("Authorization") != "cpanel demo:TESTTOKEN" {
				http.Error(w, "Access denied", http.StatusForbidden)
				return
			}
			http.ServeFile(w, r, filepath.Join("testdata", files[strings.TrimPrefix(r.URL.Path, "/execute/")]))
		})))
}

func check(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
