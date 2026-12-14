package tls

import (
	"bytes"
	gotls "crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/xtls/xray-core/common/protocol/tls/cert"
)

func TestCertificateReloadPublishesSnapshot(t *testing.T) {
	a, _ := cert.MustGenerate(nil, cert.CommonName("old.test"))
	b, _ := cert.MustGenerate(nil, cert.CommonName("new.test"))
	entry := ParseCertificate(a)
	replacement := ParseCertificate(b)
	orig := bytes.Clone(entry.Certificate)
	dir := t.TempDir()
	entry.CertificatePath = filepath.Join(dir, "cert.pem")
	entry.KeyPath = filepath.Join(dir, "key.pem")
	if err := os.WriteFile(entry.CertificatePath, replacement.Certificate, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(entry.KeyPath, replacement.Key, 0600); err != nil {
		t.Fatal(err)
	}
	config := &Config{Certificate: []*Certificate{entry}}
	before := config.BuildCertificates()
	if len(before) != 1 {
		t.Fatal("expected one certificate")
	}
	tlsConfig := config.GetTLSConfig()
	deadline := time.Now().Add(3 * time.Second)
	for {
		current, err := tlsConfig.GetCertificate(&gotls.ClientHelloInfo{})
		if err != nil {
			t.Fatal(err)
		}
		if current.Leaf.Subject.CommonName == "new.test" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("certificate never refreshed")
		}
		runtime.Gosched()
	}
	if before[0].Leaf.Subject.CommonName != "old.test" || !bytes.Equal(orig, entry.Certificate) {
		t.Fatal("reload changed an existing snapshot")
	}
	oneTime := ParseCertificate(a)
	oneTime.CertificatePath, oneTime.KeyPath = entry.CertificatePath, entry.KeyPath
	oneTime.OneTimeLoading = true
	static := (&Config{Certificate: []*Certificate{oneTime}}).GetTLSConfig()
	got, err := static.GetCertificate(&gotls.ClientHelloInfo{})
	if err != nil || got.Leaf.Subject.CommonName != "old.test" {
		t.Fatal("one-time load was not respected", err)
	}
}

func TestCertificateIssuingDuringConfigClone(t *testing.T) {
	ca, _ := cert.MustGenerate(nil, cert.Authority(true), cert.KeyUsage(x509.KeyUsageCertSign))
	entry := ParseCertificate(ca)
	entry.Usage = Certificate_AUTHORITY_ISSUE
	cfg := (&Config{Certificate: []*Certificate{entry}}).GetTLSConfig()
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Go(func() {
			name := fmt.Sprintf("host-%d.test", i)
			for range 3 {
				got, err := cfg.Clone().GetCertificate(&gotls.ClientHelloInfo{ServerName: name})
				if err != nil || got.Leaf.Subject.CommonName != name {
					t.Errorf("unexpected certificate for %s: %v", name, err)
					return
				}
			}
		})
	}
	wg.Wait()
}
