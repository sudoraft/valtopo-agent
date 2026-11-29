package localui

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"math/big"
	"net"
	"os"
	"runtime"
	"time"

	"github.com/sudoraft/valtopo-agent/internal/engine"
)

// loadCertificate returns the certificate from ui.tls in config.yaml when one is set, the self-signed one otherwise.
func (s *Server) loadCertificate(ctx context.Context, host string) (tls.Certificate, error) {
	if s.Config.TLS.CertFile != "" {
		if readableByOthers(s.Config.TLS.KeyFile) {
			s.Log.Warn("the private key of the local UI certificate is readable by every user of this machine", "file", s.Config.TLS.KeyFile)
		}
		return tls.LoadX509KeyPair(s.Config.TLS.CertFile, s.Config.TLS.KeyFile)
	}
	return s.certificate(ctx, host)
}

// readableByOthers reports whether the file's permission bits let every local user read it. Windows has no such
// bits (access is decided by the file's ACL), so it always reports false there.
func readableByOthers(path string) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().Perm()&0o004 != 0
}

// certificate returns the self-signed certificate used when the UI listens beyond loopback. It is stored in the
// database, so the browser asks to trust it only the first time; it is made again when it no longer covers the
// configured host or the machine's host name (ui.host or the host name changed), or expires within 30 days.
// A certificate set in config.yaml (ui.tls) never comes here.
func (s *Server) certificate(ctx context.Context, host string) (tls.Certificate, error) {
	certPEM, keyPEM := s.Store.Setting(ctx, engine.KeyTLSCert, ""), s.Store.Setting(ctx, engine.KeyTLSKey, "")
	if certPEM != "" && keyPEM != "" {
		pair, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
		if err == nil && covers(pair, host) {
			return pair, nil
		}
		s.Log.Info("the self-signed certificate of the local UI does not match this machine any more; creating a new one", "host", host)
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 120))
	hostname, _ := os.Hostname()
	template := &x509.Certificate{
		SerialNumber: serial, Subject: pkix.Name{CommonName: "Valtopo Agent " + hostname},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().AddDate(5, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames: []string{"localhost"}, IPAddresses: []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")},
	}
	if hostname != "" {
		template.DNSNames = append(template.DNSNames, hostname)
	}
	if ip := net.ParseIP(host); ip != nil && !ip.IsUnspecified() {
		template.IPAddresses = append(template.IPAddresses, ip)
	} else if ip == nil && host != "" && host != hostname {
		template.DNSNames = append(template.DNSNames, host)
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, addr := range addrs {
			if ipNet, ok := addr.(*net.IPNet); ok && !ipNet.IP.IsLoopback() {
				template.IPAddresses = append(template.IPAddresses, ipNet.IP)
			}
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	certPEM = string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	keyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}))
	if err := s.Store.SetSetting(ctx, engine.KeyTLSCert, certPEM); err != nil {
		return tls.Certificate{}, err
	}
	if err := s.Store.SetSetting(ctx, engine.KeyTLSKey, keyPEM); err != nil {
		return tls.Certificate{}, err
	}
	return tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
}

// covers reports whether a stored self-signed certificate is still right for this machine: it names the configured
// host and the host name, and stays valid for at least 30 more days.
func covers(pair tls.Certificate, host string) bool {
	leaf := pair.Leaf
	if leaf == nil {
		if len(pair.Certificate) == 0 {
			return false
		}
		var err error
		if leaf, err = x509.ParseCertificate(pair.Certificate[0]); err != nil {
			return false
		}
	}
	if time.Now().AddDate(0, 0, 30).After(leaf.NotAfter) {
		return false
	}
	wanted := []string{}
	if hostname, _ := os.Hostname(); hostname != "" {
		wanted = append(wanted, hostname)
	}
	if ip := net.ParseIP(host); host != "" && (ip == nil || !ip.IsUnspecified()) {
		wanted = append(wanted, host)
	}
	for _, name := range wanted {
		if leaf.VerifyHostname(name) != nil {
			return false
		}
	}
	return true
}
