package core

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// caCommonName 是抓号根证书的 CN/显示名，用于 certutil 粗查是否已安装。
const caCommonName = "WorkBuddy Pool Capture CA"

// CA 管理抓号 MITM 所需的根证书与按域名动态签发的叶子证书。
type CA struct {
	mu       sync.Mutex
	certPath string
	keyPath  string
	cert     *x509.Certificate
	key      *ecdsa.PrivateKey
	cache    map[string]*tls.Certificate
}

// NewCA 在数据目录 ca/ 下加载或生成根证书。
func NewCA(dataDir string) (*CA, error) {
	dir := filepath.Join(dataDir, "ca")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	c := &CA{
		certPath: filepath.Join(dir, "ca.crt"),
		keyPath:  filepath.Join(dir, "ca.key"),
		cache:    map[string]*tls.Certificate{},
	}
	if err := c.load(); err != nil {
		if err := c.generate(); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (c *CA) load() error {
	certPEM, err := os.ReadFile(c.certPath)
	if err != nil {
		return err
	}
	keyPEM, err := os.ReadFile(c.keyPath)
	if err != nil {
		return err
	}
	cb, _ := pem.Decode(certPEM)
	kb, _ := pem.Decode(keyPEM)
	if cb == nil || kb == nil {
		return fmt.Errorf("PEM 解码失败")
	}
	cert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return err
	}
	key, err := x509.ParseECPrivateKey(kb.Bytes)
	if err != nil {
		return err
	}
	c.cert, c.key = cert, key
	return nil
}

func (c *CA) generate() error {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: caCommonName, Organization: []string{"WorkBuddyPool"}},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return err
	}
	c.cert, c.key = cert, key

	certOut := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	keyOut := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER})
	if err := os.WriteFile(c.certPath, certOut, 0o644); err != nil {
		return err
	}
	return os.WriteFile(c.keyPath, keyOut, 0o600)
}

// CertPath 返回根证书 PEM 路径。
func (c *CA) CertPath() string { return c.certPath }

// fingerprint 返回当前 CA 的 SHA1 指纹（certutil 用大写十六进制）。
func (c *CA) fingerprint() string {
	sum := sha1.Sum(c.cert.Raw)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// hasExact 校验信任库里是否存在「当前这张」证书。
// 只按 CN 判断会在旧版证书残留时误报已安装（同名不同密钥），必须比指纹。
func (c *CA) hasExact(user bool) bool {
	args := []string{}
	if user {
		args = append(args, "-user")
	}
	args = append(args, "-verifystore", "Root", c.fingerprint())
	cmd := exec.Command("certutil", args...)
	noConsole(cmd)
	return cmd.Run() == nil
}

// storeHasName 粗查信任库里是否还有同名（CN）证书，用于清理旧证书。
func (c *CA) storeHasName(user bool) bool {
	args := []string{}
	if user {
		args = append(args, "-user")
	}
	args = append(args, "-store", "Root")
	cmd := exec.Command("certutil", args...)
	noConsole(cmd)
	out, err := cmd.Output()
	return err == nil && containsASCII(string(out), caCommonName)
}

// removeAllByName 循环删除同名证书（可能同时存在多张旧版）。
func (c *CA) removeAllByName(user bool) (removed bool, lastErr string) {
	for i := 0; i < 8; i++ {
		if !c.storeHasName(user) {
			break
		}
		args := []string{"-delstore"}
		if user {
			args = append(args, "-user")
		}
		args = append(args, "Root", caCommonName)
		cmd := exec.Command("certutil", args...)
		noConsole(cmd)
		out, err := cmd.CombinedOutput()
		if err != nil {
			lastErr = strings.TrimSpace(string(out))
			break
		}
		removed = true
	}
	return removed, lastErr
}

// IsInstalled 校验「当前这张」根证书是否已在信任库（用户库或本机库）。
func (c *CA) IsInstalled() bool {
	return c.hasExact(true) || c.hasExact(false)
}

// Install 通过 certutil 将根证书安装到当前用户信任库（无需管理员）。
// 安装前先清掉同名旧证书，避免换数据目录后新旧 CA 同名互相干扰。
// 部分机器上 certutil 会被安全软件/组策略拦截，此时回退到 PowerShell 的 Import-Certificate。
func (c *CA) Install() error {
	c.removeAllByName(true)
	cmd := exec.Command("certutil", "-addstore", "-f", "-user", "Root", c.certPath)
	noConsole(cmd)
	out, err := cmd.CombinedOutput()
	if err == nil {
		if !c.IsInstalled() {
			return fmt.Errorf("安装命令已执行，但信任库里未找到当前证书指纹，请检查安全软件是否拦截")
		}
		return nil
	}
	ps := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command",
		`Import-Certificate -FilePath $env:WB_CAPTURE_CA -CertStoreLocation Cert:\CurrentUser\Root | Out-Null`)
	ps.Env = append(os.Environ(), "WB_CAPTURE_CA="+c.certPath)
	noConsole(ps)
	out2, err2 := ps.CombinedOutput()
	if err2 == nil {
		if c.IsInstalled() {
			return nil
		}
		return fmt.Errorf("导入命令成功但信任库未找到当前证书，请手动双击 %s 安装到「受信任的根证书颁发机构（当前用户）」", c.certPath)
	}
	return fmt.Errorf("certutil 安装失败: %v: %s；PowerShell 备用安装也失败: %v: %s；可手动双击 %s 安装到「受信任的根证书颁发机构（当前用户）」",
		err, strings.TrimSpace(string(out)), err2, strings.TrimSpace(string(out2)), c.certPath)
}

// Uninstall 从信任库移除同名根证书（先用户库，再尝试本机库）。
func (c *CA) Uninstall() error {
	_, userErr := c.removeAllByName(true)
	_, machineErr := c.removeAllByName(false)
	if c.IsInstalled() {
		detail := machineErr
		if detail == "" {
			detail = userErr
		}
		if detail == "" {
			detail = "可能仍装在本机存储，需要以管理员身份卸载"
		}
		return fmt.Errorf("根证书仍在信任库中：%s", detail)
	}
	return nil
}

// LeafTLS 为目标 host 动态签发叶子证书（带缓存）。
func (c *CA) LeafTLS(host string) (*tls.Certificate, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if t, ok := c.cache[host]; ok {
		return t, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().AddDate(1, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{host},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, c.cert, &key.PublicKey, c.key)
	if err != nil {
		return nil, err
	}
	t := &tls.Certificate{Certificate: [][]byte{der, c.cert.Raw}, PrivateKey: key}
	c.cache[host] = t
	return t, nil
}

func containsASCII(s, sub string) bool {
	return len(s) > 0 && len(sub) > 0 && indexOf(s, sub) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
