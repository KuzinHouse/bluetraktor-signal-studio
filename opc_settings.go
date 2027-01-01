package main

import (
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"github.com/awcullen/opcua/server"
	"github.com/awcullen/opcua/ua"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// This is the only configuration exposed by GET. Credentials are start-only.
type opcSettings struct {
	Host, Path, Name, Policy, Auth, Username, Scope       string
	SessionsLimit, SubscriptionsLimit, SampleMs, HelloSec int
	EncryptOnly                                           bool
}
type opcCert struct{ Subject, Fingerprint, Expires string }
type opcRuntime struct {
	Cycle       []Stage
	InitialMode string
	opcStatus
	Settings                opcSettings
	Sessions, Subscriptions int
	Since                   time.Time
	Certificate             opcCert
	Client                  *opcCert
}

var opcPolicies = map[string]string{
	"Basic256Sha256":        ua.SecurityPolicyURIBasic256Sha256,
	"Aes128_Sha256_RsaOaep": ua.SecurityPolicyURIAes128Sha256RsaOaep,
	"Aes256_Sha256_RsaPss":  ua.SecurityPolicyURIAes256Sha256RsaPss,
}
var pathPattern = regexp.MustCompile("^[a-zA-Z0-9_-]+(/[a-zA-Z0-9_-]+)*$")

func opcHosts() []string {
	hosts := []string{"127.0.0.1"}
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		ip, _, e := net.ParseCIDR(a.String())
		if e == nil && ip.To4() != nil && ip.IsPrivate() && !slices.Contains(hosts, ip.String()) {
			hosts = append(hosts, ip.String())
		}
	}
	return hosts
}
func (o *opcOptions) normalize() error {
	if o.Host == "" {
		o.Host = "127.0.0.1"
	}
	if !slices.Contains(opcHosts(), o.Host) {
		return errors.New("Выберите доступный локальный IPv4")
	}
	o.Path = strings.Trim(strings.TrimSpace(o.Path), "/")
	if o.Path == "" {
		o.Path = "SignalStudio"
	}
	if len(o.Path) > 128 || !pathPattern.MatchString(o.Path) {
		return errors.New("Путь должен содержать латинские буквы, цифры, дефис или подчёркивание. Разделитель — /")
	}
	o.Name = strings.TrimSpace(o.Name)
	if o.Name == "" {
		o.Name = "Signal Studio"
	}
	if len(o.Name) > 160 || strings.ContainsAny(o.Name, "\r\n\x00") {
		return errors.New("Недопустимое название сервера")
	}
	if o.Policy == "" {
		o.Policy = "auto"
	}
	if o.Policy != "auto" && opcPolicies[o.Policy] == "" {
		return errors.New("Неизвестная политика OPC UA")
	}
	if o.Auth == "" {
		o.Auth = "anonymous"
	}
	if o.Auth != "anonymous" && o.Auth != "password" {
		return errors.New("Неизвестный способ входа")
	}
	if o.Auth == "password" {
		o.Username = strings.TrimSpace(o.Username)
		if len(o.Username) == 0 || len(o.Username) > 128 || len([]rune(o.Password)) < 12 || len(o.Password) > 256 {
			return errors.New("Укажите логин и пароль от 12 символов до 256 байт")
		}
	} else {
		o.Username = ""
	}
	if (o.Auth == "password" || o.Host != "127.0.0.1") && (!o.Secure || !o.EncryptOnly) {
		return errors.New("Для сети и входа по паролю требуется SignAndEncrypt")
	}
	if o.EncryptOnly && !o.Secure {
		return errors.New("Для шифрования включите защищённый режим")
	}
	if o.SessionsLimit == 0 {
		o.SessionsLimit = 32
	}
	if o.SubscriptionsLimit == 0 {
		o.SubscriptionsLimit = 128
	}
	if o.HelloSec == 0 {
		o.HelloSec = 10
	}
	if o.SampleMs == 0 {
		o.SampleMs = 10
	}
	if o.SessionsLimit < 1 || o.SessionsLimit > 256 || o.SubscriptionsLimit < 1 || o.SubscriptionsLimit > 2048 || o.HelloSec < 1 || o.HelloSec > 120 || o.SampleMs < 10 || o.SampleMs > 60000 {
		return errors.New("Проверьте лимиты сессий, подписок, тайм-аут и интервал выборки")
	}
	return nil
}
func certSummary(c *x509.Certificate) opcCert {
	return opcCert{c.Subject.String(), fmt.Sprintf("%X", sha256.Sum256(c.Raw)), stamp(c.NotAfter)}
}
func parsePublic(data []byte) (*x509.Certificate, error) {
	if len(data) > 65536 {
		return nil, errors.New("Сертификат превышает 64 КБ")
	}
	if b, rest := pem.Decode(data); b != nil {
		if b.Type != "CERTIFICATE" || len(strings.TrimSpace(string(rest))) != 0 {
			return nil, errors.New("Нужен один открытый сертификат")
		}
		data = b.Bytes
	}
	c, e := x509.ParseCertificate(data)
	if e != nil {
		return nil, errors.New("Ожидается открытый сертификат X.509 в PEM или DER")
	}
	if time.Now().Before(c.NotBefore) || time.Now().After(c.NotAfter) {
		return nil, errors.New("Сертификат вне срока действия")
	}
	if key, ok := c.PublicKey.(*rsa.PublicKey); !ok || key.N.BitLen() < 2048 {
		return nil, errors.New("Нужен сертификат RSA от 2048 бит")
	}
	return c, nil
}
func opcDirectory(host string) (string, error) {
	base, e := os.UserConfigDir()
	if e != nil {
		return "", e
	}
	dir := filepath.Join(base, "SignalStudio", "opcua")
	if host != "127.0.0.1" {
		dir = filepath.Join(dir, host)
	}
	return dir, nil
}
func opcPublic(host string) (*x509.Certificate, string, string, string, error) {
	dir, e := opcDirectory(host)
	if e != nil {
		return nil, "", "", "", e
	}
	cert, key, e := identity(dir, host)
	if e != nil {
		return nil, "", "", "", e
	}
	data, e := os.ReadFile(cert)
	if e != nil {
		return nil, "", "", "", e
	}
	c, e := parsePublic(data)
	if e == nil {
		e = c.VerifyHostname(host)
	}
	return c, dir, cert, key, e
}
func (o *opcOptions) serverOptions(trusted string) []server.Option {
	caps := ua.NewServerCapabilities()
	caps.MinSupportedSampleRate = float64(o.SampleMs)
	opts := []server.Option{server.WithServerCapabilities(caps), server.WithTrustedCertificatesPaths(trusted, ""), server.WithShutdownCountdown(0), server.WithMaxSessionCount(uint32(o.SessionsLimit)), server.WithMaxSubscriptionCount(uint32(o.SubscriptionsLimit)), server.WithHelloTimeout(time.Duration(o.HelloSec) * time.Second), server.WithServerDiagnostics()}
	if o.Auth == "password" {
		user := o.Username
		want := sha256.Sum256([]byte(o.Password))
		opts = append(opts, server.WithAuthenticateUserNameIdentityFunc(func(id ua.UserNameIdentity, _, _ string) error {
			got := sha256.Sum256([]byte(id.Password))
			if subtle.ConstantTimeCompare(got[:], want[:]) != 1 || id.UserName != user {
				return ua.BadUserAccessDenied
			}
			return nil
		}))
	} else {
		opts = append(opts, server.WithAnonymousIdentity())
	}
	if !o.Secure {
		opts = append(opts, server.WithSecurityPolicyNone())
	}
	if o.EncryptOnly {
		opts = append(opts, server.WithEncryptionRequired())
	}
	if o.Policy != "auto" {
		opts = append(opts, server.WithSecurityPolicyURIs(opcPolicies[o.Policy]))
	}
	return opts
}
func opcInfo(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != "GET" {
		return false
	}
	q := r.URL.Query()
	if q.Get("hosts") == "1" {
		json.NewEncoder(w).Encode(opcHosts())
		return true
	}
	if q.Get("cert") == "1" {
		host := q.Get("host")
		if !slices.Contains(opcHosts(), host) {
			http.Error(w, "IPv4", 400)
			return true
		}
		c, _, _, _, e := opcPublic(host)
		if e != nil {
			http.Error(w, e.Error(), 400)
			return true
		}
		w.Header().Set("Content-Type", "application/pkix-cert")
		w.Header().Set("Content-Disposition", "attachment; filename=SignalStudio.der")
		w.Write(c.Raw)
		return true
	}
	return false
}
