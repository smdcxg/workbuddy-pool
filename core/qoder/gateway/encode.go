package gateway

import "encoding/base64"

// Qoder 自定义 Base64 变体（逆向自官方客户端）：
//
//	std = standard_base64(plain)
//	a   = len(std) // 3
//	rearranged = std[n-a:] + std[a:n-a] + std[:a]   （尾/中/首 三段轮转）
//	逐字符按自定义字母表映射，'=' -> '$'
//
// 用于 agent_chat_generation 请求体编码（Encode=1）。
const (
	qoderCustomAlphabet = "_doRTgHZBKcGVjlvpC,@aFSx#DPuNJme&i*MzLOEn)sUrthbf%Y^w.(kIQyXqWA!"
	qoderPad            = "$"
)

var stdToCustom = func() [128]byte {
	var m [128]byte
	std := "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	for i := 0; i < 64; i++ {
		m[std[i]] = qoderCustomAlphabet[i]
	}
	m['='] = qoderPad[0]
	return m
}()

// EncodeBody 把明文编码成 Qoder 自定义 Base64 变体。
func EncodeBody(plain []byte) string {
	std := base64.StdEncoding.EncodeToString(plain)
	n := len(std)
	a := n / 3
	rearranged := std[n-a:] + std[a:n-a] + std[:a]
	out := make([]byte, len(rearranged))
	for i := 0; i < len(rearranged); i++ {
		c := rearranged[i]
		if c < 128 {
			if m := stdToCustom[c]; m != 0 {
				out[i] = m
				continue
			}
		}
		out[i] = c
	}
	return string(out)
}
