package qoder

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

// 活动/签到链路的机器身份（移植自 qoder2api-hub）：
// 原生桥 runtime-info.exe 输出真机身份，机器级（同机所有账号共用）。
//   - 调用契约：runtime-info.exe <环境码>（国际版桌面端 US_ONLINE="3"），
//     机器头随时间轮换，写死的抓包值会过期（RISK_BLOCKED 根因）。
//   - 输出由组件种子文件 $HOME/.config/.locale_cfg 决定：同种子重复调用返回
//     同一身份；换身份只能"清种子 + 重调组件"。
//   - 缓存：内存 30 分钟 + 落盘 machine_identity.json。
type MachineIdentity struct {
	MachineID    string `json:"machineId"` // 设备 UUID（runtime-info 不提供，取真机抓包值）
	MachineToken string `json:"machineToken"`
	MachineType  string `json:"machineType"`
	MachineCode  string `json:"machineCode"`
	Hostname     string `json:"hostname"`
	At           int64  `json:"at"` // 采样时间（毫秒）
}

// deviceMachineUUID 本机 IDE 的真实设备 UUID（cosy-machineid，来自 IDE 实测流量）。
const deviceMachineUUID = "2b75aefe-7836-4130-abce-78d3e2816727"

// 早期抓包值兜底（runtime-info 不可用时退化为旧行为）。
var fallbackIdentity = MachineIdentity{
	MachineID:    deviceMachineUUID,
	MachineToken: "P1gAAtZfY1N5xoT8Byd1TlndTv4HhKiP3j5si2MnBym6cBuIncKbx5KcaMyLtjUhjzGUq2ksDVJmthIUpykaPaa9",
	MachineType:  "bad0ad451433c8744f",
	MachineCode:  "7adc1b26766d343bd2",
}

const nativeIdentityTTL = 30 * time.Minute

var nativeCache struct {
	sync.Mutex
	at  time.Time
	val MachineIdentity
}

func machineIdentityCachePath() string {
	return filepath.Join(os.Getenv("APPDATA"), "workbuddy-pool", "qoder-machine-identity.json")
}

// NativeMachineIdentity 取当前真机身份。
// force=true 时跳过全部缓存并清组件种子重取（服务端不认可当前身份时的自愈，
// 同种子下组件只会返回同一个身份，不清种子换不出新身份）。
func NativeMachineIdentity(force bool) MachineIdentity {
	nativeCache.Lock()
	defer nativeCache.Unlock()
	if !force && time.Since(nativeCache.at) < nativeIdentityTTL && nativeCache.val.MachineToken != "" {
		return nativeCache.val
	}
	if !force {
		// 先试落盘缓存（进程重启后不用重跑官方二进制）
		if v, ok := loadIdentityDisk(); ok && v.MachineToken != "" {
			nativeCache.at, nativeCache.val = time.Now(), v
			return v
		}
	} else {
		purgeIdentitySeed()
	}
	out := fallbackIdentity
	out.Hostname, _ = os.Hostname()
	exe := filepath.Join(os.Getenv("LOCALAPPDATA"), "Programs", "Qoder", "resources", "umid", "runtime-info.exe")
	// 官方桌面端同款环境码：国际版 US_ONLINE="3"（国内版 ONLINE="0"）。
	if b, err := exec.Command(exe, "3").Output(); err == nil {
		var r struct {
			MachineToken string `json:"machineToken"`
			MachineType  string `json:"machineType"`
			MachineCode  string `json:"machineCode"`
		}
		if json.Unmarshal(b, &r) == nil && r.MachineToken != "" {
			out.MachineToken = r.MachineToken
			out.MachineType = r.MachineType
			out.MachineCode = r.MachineCode
		}
	}
	out.At = time.Now().UnixMilli()
	nativeCache.at, nativeCache.val = time.Now(), out
	saveIdentityDisk(out)
	return out
}

func loadIdentityDisk() (MachineIdentity, bool) {
	var v MachineIdentity
	b, err := os.ReadFile(machineIdentityCachePath())
	if err != nil {
		return v, false
	}
	if json.Unmarshal(b, &v) != nil {
		return v, false
	}
	if v.Hostname == "" {
		v.Hostname, _ = os.Hostname()
	}
	return v, true
}

func saveIdentityDisk(v MachineIdentity) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return
	}
	tmp := machineIdentityCachePath() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		_ = os.Rename(tmp, machineIdentityCachePath())
	}
}

// purgeIdentitySeed 删除组件身份种子 $HOME/.config/.locale_cfg（缺失即忽略）。
// 只在"显式换身份"路径调用（服务端不认可当前身份时）。
func purgeIdentitySeed() {
	path := filepath.Join(os.Getenv("USERPROFILE"), ".config", ".locale_cfg")
	if _, err := os.Stat(path); err == nil {
		_ = os.Remove(path)
	}
}
