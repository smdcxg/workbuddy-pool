package trae

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"
)

// Trae CN 把 iCubeAuthInfo://icube.cloudide 存成 "tc" 封装：
// [6B header][32B random][AES-128-CBC data]，明文前 64B 是 SHA-512 校验。
var (
	saltA = []byte{82, 9, 106, 213, 48, 54, 165, 56, 191, 64, 163, 158, 129, 243, 215, 251, 124, 227, 57, 130, 155, 47, 255, 135, 52, 142, 67, 68, 196, 222, 233, 203, 84, 123, 148, 50, 166, 194, 35, 61, 238, 76, 149, 11, 66, 250, 195, 78, 8, 46, 161, 102, 40, 217, 36, 178, 118, 91, 162, 73, 109, 139, 209, 37}
	saltB = []byte{31, 221, 168, 51, 136, 7, 199, 49, 177, 18, 16, 89, 39, 128, 236, 95, 96, 81, 127, 169, 25, 181, 74, 13, 45, 229, 122, 159, 147, 201, 156, 239, 160, 224, 59, 77, 174, 42, 245, 176, 200, 235, 187, 60, 131, 83, 153, 97, 23, 43, 4, 126, 186, 119, 214, 38, 225, 105, 20, 99, 85, 33, 12, 125}
	saltC = []byte{191, 192, 216, 250, 122, 246, 220, 97, 31, 254, 98, 27, 8, 72, 71, 176, 135, 99, 96, 18, 127, 101, 203, 104, 211, 102, 191, 125, 37, 72, 150, 156, 51, 229, 121, 35, 17, 153, 141, 177, 110, 131, 150, 128, 172, 255, 254, 6, 18, 140, 55, 62, 236, 249, 135, 64, 135, 12, 117, 4, 89, 149, 168, 209}
	saltD = []byte{246, 204, 26, 232, 232, 70, 129, 109, 223, 146, 169, 242, 23, 241, 105, 145, 50, 196, 165, 42, 254, 120, 3, 54, 244, 207, 209, 85, 53, 6, 138, 106, 175, 148, 31, 204, 186, 186, 165, 182, 87, 142, 49, 10, 39, 110, 26, 154, 86, 56, 173, 125, 18, 64, 198, 225, 99, 99, 83, 82, 191, 134, 76, 170}
)

type storageAuth struct {
	Token            string          `json:"token"`
	RefreshToken     string          `json:"refreshToken"`
	ExpiredAt        string          `json:"expiredAt"`
	RefreshExpiredAt string          `json:"refreshExpiredAt"`
	TokenReleaseAt   string          `json:"tokenReleaseAt"`
	UserID           string          `json:"userId"`
	Host             string          `json:"host"`
	UserRegion       json.RawMessage `json:"userRegion"`
	Account          struct {
		Username string `json:"username"`
		Email    string `json:"email"`
		Scope    string `json:"scope"`
		UserTag  string `json:"userTag"`
	} `json:"account"`
}

type localStorage struct {
	Auth         storageAuth
	MachineID    string
	SQMID        string
	DevDevice    string
	DeviceID     string
	BuildVersion string
	Path         string
}

func xorSalts(a, b []byte) []byte {
	out := make([]byte, 64)
	for i := 0; i < 64; i++ {
		out[i] = a[i] ^ b[i]
	}
	return out
}

func decryptTC(buf []byte) ([]byte, error) {
	if len(buf) < 6+32+64+16 {
		return nil, fmt.Errorf("tc 数据过短")
	}
	header := buf[:6]
	var salt []byte
	switch {
	case bytes.Equal(header, []byte{0x74, 0x63, 0x05, 0x10, 0x00, 0x00}):
		salt = xorSalts(saltA, saltB)
	case bytes.Equal(header, []byte{18, 57, 32, 32, 2, 3}):
		salt = xorSalts(saltC, saltD)
	default:
		return nil, fmt.Errorf("未知 tc 头: %x", header)
	}
	rnd := buf[6:38]
	enc := buf[38:]

	h1 := sha512.Sum512(rnd)
	h2 := sha512.New()
	h2.Write(h1[:])
	h2.Write(salt)
	sum := h2.Sum(nil)
	block, err := aes.NewCipher(sum[:16])
	if err != nil {
		return nil, err
	}
	if len(enc)%aes.BlockSize != 0 {
		return nil, fmt.Errorf("密文长度不是块大小整数倍")
	}
	out := make([]byte, len(enc))
	cipher.NewCBCDecrypter(block, sum[16:32]).CryptBlocks(out, enc)
	if n := pkcs7PadLen(out); n > 0 {
		out = out[:len(out)-n]
	}
	if len(out) < 64 {
		return nil, fmt.Errorf("解密结果过短")
	}
	stored := out[:64]
	plain := out[64:]
	check := sha512.Sum512(plain)
	if !bytes.Equal(stored, check[:]) {
		return nil, fmt.Errorf("校验失败（密钥或数据不匹配）")
	}
	return plain, nil
}

func pkcs7PadLen(b []byte) int {
	if len(b) == 0 {
		return 0
	}
	n := int(b[len(b)-1])
	if n <= 0 || n > aes.BlockSize || n > len(b) {
		return 0
	}
	for _, c := range b[len(b)-n:] {
		if int(c) != n {
			return 0
		}
	}
	return n
}

// readLocalAuth 读取指定区域 Trae 的 storage.json 并解出认证信息。
func readLocalAuth(region string) (*localStorage, error) {
	var lastErr error
	for _, p := range storagePaths(region) {
		raw, err := os.ReadFile(p)
		if err != nil {
			lastErr = err
			continue
		}
		var top map[string]json.RawMessage
		if err := json.Unmarshal(raw, &top); err != nil {
			lastErr = fmt.Errorf("%s 解析失败: %w", p, err)
			continue
		}
		var authRaw string
		_ = json.Unmarshal(top["iCubeAuthInfo://icube.cloudide"], &authRaw)
		if strings.TrimSpace(authRaw) == "" {
			lastErr = fmt.Errorf("%s 没有 iCubeAuthInfo://icube.cloudide", p)
			continue
		}
		var auth storageAuth
		trimmed := strings.TrimSpace(authRaw)
		if strings.HasPrefix(trimmed, "{") || strings.HasPrefix(trimmed, "\"") {
			if err := json.Unmarshal([]byte(authRaw), &auth); err != nil {
				lastErr = fmt.Errorf("%s 明文认证解析失败: %w", p, err)
				continue
			}
		} else {
			buf, err := base64.StdEncoding.DecodeString(authRaw)
			if err != nil {
				lastErr = fmt.Errorf("%s base64 解码失败: %w", p, err)
				continue
			}
			plain, err := decryptTC(buf)
			if err != nil {
				lastErr = fmt.Errorf("%s 解密失败: %w", p, err)
				continue
			}
			if err := json.Unmarshal(plain, &auth); err != nil {
				lastErr = fmt.Errorf("%s 认证 JSON 解析失败: %w", p, err)
				continue
			}
		}
		ls := &localStorage{Auth: auth, Path: p}
		_ = json.Unmarshal(top["telemetry.machineId"], &ls.MachineID)
		_ = json.Unmarshal(top["telemetry.sqmId"], &ls.SQMID)
		_ = json.Unmarshal(top["telemetry.devDeviceId"], &ls.DevDevice)
		_ = json.Unmarshal(top["iCubeLastVersion"], &ls.BuildVersion)
		for k := range top {
			if strings.HasPrefix(k, "iCubeAuthInfo://icube-dc:") {
				if id := strings.TrimSpace(strings.TrimPrefix(k, "iCubeAuthInfo://icube-dc:")); id != "" {
					ls.DeviceID = id
					break
				}
			}
		}
		ls.DeviceID = firstNonEmpty(ls.DeviceID, ls.DevDevice)
		return ls, nil
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("未找到 Trae CN 的 storage.json")
	}
	return nil, lastErr
}

// normalizeBuildCode 把 iCubeLastVersion 转成上游接受的数字版本码；点分构建号用固定回退值。
func normalizeBuildCode(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return defaultIdeCode
	}
	for _, r := range v {
		if r < '0' || r > '9' {
			return defaultIdeCode
		}
	}
	return v
}

func msFromString(s string) int64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t.UnixMilli()
	}
	if t, err := time.Parse("2006-01-02T15:04:05", s); err == nil {
		return t.UnixMilli()
	}
	return 0
}
