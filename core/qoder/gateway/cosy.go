package gateway

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/md5"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"net/url"
	"sort"
	"strings"
	"time"
)

// COSY 协议常量（对齐 qodercli 1.1.75，与 qoder2api-hub 移植同源）。
const (
	CosyVersion   = "1.1.75"
	CosyUA        = "undici"
	CosyClientTyp = "5"
)

// 官方客户端硬编码的服务端 RSA-1024 公钥（SPKI DER，模幂运算加密会话密钥）。
var cosyServerPubN, cosyServerPubE = mustParseRSAPub()

func mustParseRSAPub() (*big.Int, int) {
	// MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDA8iMH5c02LilrsERw9t6Pv5Nc
	// 4k6Pz1EaDicBMpdpxKduSZu5OANqUq8er4GM95omAGIOPOh+Nx0spthYA2BqGz+l
	// 6HRkPJ7S236FZz73In/KVuLnwI8JJ2CbuJap8kvheCCZpmAWpb/cPx/3Vr/J6I17
	// XcW+ML9FoCI6AOvOzwIDAQAB
	der, _ := base64.StdEncoding.DecodeString(
		"MIGfMA0GCSqGSIb3DQEBAQUAA4GNADCBiQKBgQDA8iMH5c02LilrsERw9t6Pv5Nc" +
			"4k6Pz1EaDicBMpdpxKduSZu5OANqUq8er4GM95omAGIOPOh+Nx0spthYA2BqGz+l" +
			"6HRkPJ7S236FZz73In/KVuLnwI8JJ2CbuJap8kvheCCZpmAWpb/cPx/3Vr/J6I17" +
			"XcW+ML9FoCI6AOvOzwIDAQAB")
	// SubjectPublicKeyInfo ::= SEQUENCE { AlgorithmIdentifier, BIT STRING }
	n, e, err := parseSPKI(der)
	if err != nil {
		panic("cosy: 内置 RSA 公钥解析失败: " + err.Error())
	}
	return n, e
}

func readTLV(buf []byte, i int) (tag byte, val []byte, next int, err error) {
	if i+2 > len(buf) {
		return 0, nil, 0, fmt.Errorf("tlv: 截断")
	}
	tag = buf[i]
	ln := int(buf[i+1])
	j := i + 2
	if ln&0x80 != 0 {
		cnt := ln & 0x7F
		if j+cnt > len(buf) {
			return 0, nil, 0, fmt.Errorf("tlv: 长格式截断")
		}
		ln = 0
		for k := 0; k < cnt; k++ {
			ln = ln<<8 | int(buf[j+k])
		}
		j += cnt
	}
	if j+ln > len(buf) {
		return 0, nil, 0, fmt.Errorf("tlv: 值截断")
	}
	return tag, buf[j : j+ln], j + ln, nil
}

func parseSPKI(der []byte) (*big.Int, int, error) {
	_, seq, _, err := readTLV(der, 0)
	if err != nil {
		return nil, 0, err
	}
	_, _, i, err := readTLV(seq, 0) // AlgorithmIdentifier
	if err != nil {
		return nil, 0, err
	}
	_, bits, _, err := readTLV(seq, i) // BIT STRING
	if err != nil {
		return nil, 0, err
	}
	if len(bits) < 2 || bits[0] != 0 {
		return nil, 0, fmt.Errorf("bit string 头异常")
	}
	_, rsaseq, _, err := readTLV(bits[1:], 0)
	if err != nil {
		return nil, 0, err
	}
	_, nbuf, j, err := readTLV(rsaseq, 0)
	if err != nil {
		return nil, 0, err
	}
	_, ebuf, _, err := readTLV(rsaseq, j)
	if err != nil {
		return nil, 0, err
	}
	return new(big.Int).SetBytes(nbuf), int(new(big.Int).SetBytes(ebuf).Int64()), nil
}

// rsaPKCS1v15Encrypt 与官方客户端同构：type2 填充 + 模幂。Go 标准库
// rsa.EncryptPKCS1v15 每次填充需传入 rand；这里直接复用标准库。
func rsaPKCS1v15Encrypt(plain []byte) ([]byte, error) {
	pub := &rsa.PublicKey{N: cosyServerPubN, E: cosyServerPubE}
	if len(plain) > pub.Size()-11 {
		return nil, fmt.Errorf("消息过长: %d > %d", len(plain), pub.Size()-11)
	}
	return rsa.EncryptPKCS1v15(rand.Reader, pub, plain)
}

func aesCBCEncrypt(plain, key, iv []byte) ([]byte, error) {
	if len(key) != 16 || len(iv) != 16 {
		return nil, fmt.Errorf("aes key/iv 必须 16 字节")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	pad := 16 - len(plain)%16
	data := append([]byte{}, plain...)
	for i := 0; i < pad; i++ {
		data = append(data, byte(pad))
	}
	out := make([]byte, len(data))
	mode := cipher.NewCBCEncrypter(block, iv)
	mode.CryptBlocks(out, data)
	return out, nil
}

// jsonSortedCompact：键排序 + 无空白紧凑 JSON（服务端签名字节与此强绑定）。
func jsonSortedCompact(m map[string]any) []byte {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var sb strings.Builder
	sb.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			sb.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		v := m[k]
		if v == nil {
			v = ""
		}
		vb, err := json.Marshal(v)
		if err != nil {
			vb = []byte(`""`)
		}
		sb.Write(kb)
		sb.WriteByte(':')
		sb.Write(vb)
	}
	sb.WriteByte('}')
	return []byte(sb.String())
}

// ---------------------------------------------------------------------------
// 设备指纹稳定派生（与 qoder2api-hub 的 qoder_fingerprint 同构）
// ---------------------------------------------------------------------------

func md5Hex(s string) string {
	h := md5.Sum([]byte(s))
	return hex.EncodeToString(h[:])
}

// DeriveID 由 uid+salt 稳定派生带连字符的 UUIDv4 形态标识（版本位 4、变体位 a）。
func DeriveID(uid, salt string) string {
	h := md5Hex(salt + ":" + uid)
	h = h[:12] + "4" + h[13:16] + "a" + h[17:]
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// DeriveMachineType 稳定派生 18 位去横线 machine_type。
func DeriveMachineType(uid string) string {
	return strings.ReplaceAll(DeriveID(uid, "machinetype"), "-", "")[:18]
}

// DeriveMachineToken 稳定派生 machine_token（base64url 风格随机串外观）。
func DeriveMachineToken(uid string) string {
	h := sha512.Sum512([]byte("machinetoken:" + uid))
	return base64RawURLEncode(h[:])[:43]
}

func base64RawURLEncode(b []byte) string {
	s := base64.URLEncoding.EncodeToString(b)
	return strings.TrimRight(s, "=")
}

// newUUID 生成随机的 36 位标准 UUID（与官方 requestId 同形）。
func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0F) | 0x40
	b[8] = (b[8] & 0x3F) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// MachineHostname 按账号稳定派生主机名（形如 DESKTOP-1A2B3C4）。
func MachineHostname(uid string) string {
	return "DESKTOP-" + strings.ToUpper(md5Hex("hostname:" + uid)[:7])
}

// ---------------------------------------------------------------------------
// COSY 会话
// ---------------------------------------------------------------------------

// CosySession 单账号的 COSY 签名会话。机器系列字段按账号 UID 稳定派生；
// tempKey/cosyKey/info 在会话创建时生成，access token 轮换后整体重建。
type CosySession struct {
	UID          string
	MachineID    string
	MachineToken string
	MachineType  string
	MachineHost  string
	AccessToken  string
	RefreshToken string
	UserType     string
	Nickname     string
	OrgID        string
	OrgName      string

	tempKey string
	cosyKey string
	info    string
}

// NewCosySession 创建签名会话（tempKey 官方实现为 16 个十六进制字符 = 64bit 熵，
// 且作为 AES key/iv 的字节序列必须与官方逐字节一致，不得单方面"加固"）。
func NewCosySession(uid, nickname, accessToken, refreshToken, userType, orgID, orgName string) *CosySession {
	cs := &CosySession{
		UID:          uid,
		MachineID:    DeriveID(uid, "machine"),
		MachineToken: DeriveMachineToken(uid),
		MachineType:  DeriveMachineType(uid),
		MachineHost:  MachineHostname(uid),
		AccessToken:  accessToken,
		RefreshToken: refreshToken,
		UserType:     userType,
		Nickname:     nickname,
		OrgID:        orgID,
		OrgName:      orgName,
	}
	if cs.UserType == "" {
		cs.UserType = "personal_professional_trial"
	}
	// tempKey：与官方一致取 16 个 hex 字符（uuid4().hex[:16]）
	var b [16]byte
	_, _ = rand.Read(b[:])
	cs.tempKey = hex.EncodeToString(b[:])[:16]

	wrapped, err := rsaPKCS1v15Encrypt([]byte(cs.tempKey))
	if err == nil {
		cs.cosyKey = base64.StdEncoding.EncodeToString(wrapped)
	}
	identity := map[string]any{
		"name":                 cs.Nickname,
		"aid":                  cs.UID,
		"uid":                  cs.UID,
		"yx_uid":               "",
		"organization_id":      cs.OrgID,
		"organization_name":    cs.OrgName,
		"user_type":            cs.UserType,
		"security_oauth_token": cs.AccessToken,
		"refresh_token":        cs.RefreshToken,
	}
	plain := jsonSortedCompact(identity)
	enc, err := aesCBCEncrypt(plain, []byte(cs.tempKey), []byte(cs.tempKey))
	if err == nil {
		cs.info = base64.StdEncoding.EncodeToString(enc)
	}
	return cs
}

// Bearer 返回 (payload, date, bearer)。签名覆盖 body 与去掉 /algo 前缀的 path。
func (cs *CosySession) Bearer(body, rawURL string) (string, string, string) {
	path := "/"
	if u, err := url.Parse(rawURL); err == nil && u.Path != "" {
		path = u.Path
	}
	if strings.HasPrefix(path, "/algo") {
		path = path[len("/algo"):]
	}
	payload := map[string]any{
		"cosyVersion": CosyVersion,
		"ideVersion":  "",
		"info":        cs.info,
		"requestId":   newUUID(),
		"version":     "v1",
	}
	payloadB64 := base64.StdEncoding.EncodeToString(jsonSortedCompact(payload))
	date := fmt.Sprintf("%d", time.Now().Unix())
	raw := strings.Join([]string{payloadB64, cs.cosyKey, date, body, path}, "\n")
	sig := md5.Sum([]byte(raw))
	return payloadB64, date, "Bearer COSY." + payloadB64 + "." + hex.EncodeToString(sig[:])
}

// Headers 构造一次推理请求的完整 COSY 签名头。
func (cs *CosySession) Headers(body, rawURL, modelKey string, sse bool, accept string) map[string]string {
	if accept == "" {
		accept = "text/event-stream"
	}
	_, date, bearer := cs.Bearer(body, rawURL)
	h := map[string]string{
		"cosy-data-policy":      "agree",
		"content-type":          "application/json",
		"cosy-business-product": "cli",
		"cosy-business-type":    "agent",
		"cosy-scene":            "assistant",
		"cosy-clienttype":       CosyClientTyp,
		"cosy-date":             date,
		"cosy-user":             cs.UID,
		"cosy-key":              cs.cosyKey,
		"accept":                accept,
		"authorization":         bearer,
		"accept-encoding":       "identity",
		"cosy-version":          CosyVersion,
		"cosy-machineid":        cs.MachineID,
		"cosy-machinetoken":     cs.MachineToken,
		"cosy-machinetype":      cs.MachineType,
		"cosy-clientip":         "169.254.198.161",
		"login-version":         "v2",
		"user-agent":            CosyUA,
		"cosy-machineos":        "x86_64_win32",
	}
	if sse {
		h["cosy-machinehostname"] = cs.MachineHost
		h["cache-control"] = "no-cache"
	}
	if modelKey != "" {
		h["x-model-key"] = modelKey
		h["x-model-source"] = "system"
	}
	return h
}
