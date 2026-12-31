package app

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"xiaoya/internal/conversation"
	"xiaoya/internal/reminder"
)

type toolbox struct {
	weather  *weatherClient
	jobs     *reminder.Agenda
	command  func(string, ...string) (string, error)
	now      func() time.Time
	volumeMu sync.Mutex
}

func deviceNow() time.Time { return time.Now().In(reminder.Zone) }

func (a *App) execute(binary string, args ...string) (string, error) {
	c, cancel := context.WithTimeout(a.ctx, 5*time.Second)
	defer cancel()
	b, e := exec.CommandContext(c, binary, args...).Output()
	return string(b), e
}

func (a *App) makeTools() *toolbox {
	key, _ := os.ReadFile(a.cfg.AmapKeyFile)
	return &toolbox{
		weather: newWeatherClient(string(key), a.cfg.DataDir, a.http, deviceNow),
		jobs:    reminder.New(a.cfg.DataDir),
		command: a.execute,
		now:     deviceNow,
	}
}

var (
	percentage = regexp.MustCompile(`\[([0-9]+)%\]`)
	setVolume  = regexp.MustCompile(`^(?:把|将)?(?:音量|声音)(?:调到|调成|设置为|设为|调至|调为|设置成|调整到|调节到|设置到)?(?:百分之)?(` + conversation.NumberPattern + `)%?$`)
)

func (t *toolbox) volume(delta, target int) string {
	n, msg := t.masterLevel(delta, target)
	if msg != "" {
		return msg
	}
	return fmt.Sprintf("当前音量百分之%d。", n)
}

func (t *toolbox) masterLevel(delta, target int) (int, string) {
	t.volumeMu.Lock()
	defer t.volumeMu.Unlock()
	read := func() int {
		raw, e := t.command("amixer", "get", "Master")
		m := percentage.FindStringSubmatch(raw)
		if e != nil || m == nil {
			return -1
		}
		n, _ := strconv.Atoi(m[1])
		return n
	}
	n := read()
	if n < 0 {
		return -1, "读取音量失败。"
	}
	if delta != 0 {
		target = min(100, max(0, n+delta))
	}
	if target >= 0 {
		if target > 100 {
			return -1, "请说百分之零到百分之一百之间的音量。"
		}
		if target != n {
			// This device exposes raw levels 0..99.
			_, e := t.command("amixer", "-q", "set", "Master", strconv.Itoa((target*99+50)/100))
			if e != nil {
				return -1, "音量调节失败。"
			}
			n = read()
			if n < 0 {
				return -1, "无法核实调节后的音量。"
			}
		}
	}
	return n, ""
}

func (t *toolbox) bluetooth(action string) string {
	status := func() (bool, error) {
		s, e := t.command("hciconfig", "hci0")
		return strings.Contains(s, "UP RUNNING"), e
	}
	on, e := status()
	if e != nil {
		return "无法读取蓝牙状态。"
	}
	const watch = "/data/app/bin/btwatch.sh"
	if action == "off" && on {
		con, e := t.command("hcitool", "con")
		if e != nil || strings.Contains(con, "ACL") {
			return "请先断开蓝牙连接，再关闭蓝牙。"
		}
		if _, e = t.command(watch, "stop"); e != nil {
			return "无法暂停蓝牙自动开启。"
		}
		if _, e = t.command("hciconfig", "hci0", "down"); e != nil {
			t.command(watch, "start")
			return "关闭蓝牙失败。"
		}
	}
	if action == "on" {
		if _, e = t.command(watch, "start"); e != nil {
			return "蓝牙启动失败。"
		}
		if !on {
			time.Sleep(1500 * time.Millisecond)
		}
	}
	on, e = status()
	if e != nil {
		return "蓝牙状态暂时无法确认。"
	}
	if on {
		return "蓝牙已开启。"
	}
	return "蓝牙已关闭。"
}

func (t *toolbox) status() string {
	ip, _ := t.command("ip", "-4", "addr", "show", "wlan0")
	net := "无线网络没有地址。"
	if strings.Contains(ip, "inet ") {
		net = "无线网络已连接。"
	}
	return net + t.volume(0, -1) + t.bluetooth("") + t.now().Format("现在是15点04分。")
}

func (t *toolbox) direct(callCtx context.Context, speak func(string) ([]byte, error), text string) string {
	q := strings.NewReplacer(" ", "", "％", "%", "：", ":", "，", "", ",", "").Replace(strings.Trim(text, " ！。!?.？"))
	for _, p := range []string{"小雅小雅", "小雅", "请", "帮我", "给我"} {
		q = strings.TrimPrefix(q, p)
	}
	switch q {
	case "音量是多少", "现在音量是多少", "现在音量多少", "当前音量", "查询音量", "音量多大", "现在的音量是多少":
		return t.volume(0, -1)
	case "声音大一点", "大声一点", "大声点", "调大音量", "音量调大一点", "把音量调大一点", "音量加一点", "音量调大", "音量大一点":
		return t.volume(5, -1)
	case "声音小一点", "小声一点", "小声点", "调小音量", "音量调小一点", "把音量调小一点", "音量减一点", "音量调小", "音量小一点":
		return t.volume(-5, -1)
	case "打开蓝牙", "开启蓝牙", "把蓝牙打开":
		return t.bluetooth("on")
	case "关闭蓝牙", "关掉蓝牙", "把蓝牙关掉", "把蓝牙关闭":
		return t.bluetooth("off")
	case "蓝牙状态", "蓝牙开了吗", "蓝牙打开了吗":
		return t.bluetooth("")
	case "设备状态", "查询设备状态", "查看设备状态", "音箱状态":
		return t.status()
	case "几点了", "现在几点", "现在几点了", "现在是什么时间":
		return t.now().Format("现在是15点04分。")
	case "查看提醒", "查看闹钟", "有哪些提醒", "我的提醒", "有哪些闹钟", "查看所有提醒":
		return t.jobs.List()
	}
	if v := setVolume.FindStringSubmatch(q); v != nil {
		return t.volume(0, conversation.Number(v[1]))
	}
	if t.weather != nil {
		if reply := t.weather.handle(callCtx, q); reply != "" {
			return reply
		}
	}
	if t.jobs != nil {
		return t.jobs.Request(speak, q, t.now())
	}
	return ""
}

// Only read-only, no-argument tools can be selected by the model.
var reads = map[string]string{
	"speaker_status": "查询这台小雅音箱的音量、蓝牙、无线网络和当前时间",
	"list_reminders": "查询已设置的提醒和闹钟",
	"read_memory":    "仅在用户明确要求查看已保存记忆时使用",
}

func schemas() []any {
	var a []any
	for k, d := range reads {
		a = append(a, map[string]any{
			"type": "function",
			"function": map[string]any{
				"name":        k,
				"description": d,
				"parameters":  map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
			},
		})
	}
	return a
}

func (t *toolbox) lookup(memories *conversation.Store, name, q string) string {
	switch name {
	case "speaker_status":
		return t.status()
	case "list_reminders":
		return t.jobs.List()
	case "read_memory":
		if memories != nil && (strings.Contains(q, "记忆") || strings.Contains(q, "记住")) {
			r, _ := memories.Command(new(conversation.Session), "查看记忆")
			return r
		}
	}
	return "请直接说查看记忆、查询设备状态或查看提醒。"
}

func (a *App) runScheduler() {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-a.ctx.Done():
			return
		case <-tick.C:
			if a.tools.jobs.Due(a.tools.now()) {
				a.audioLock.Lock()
				if owner() {
					a.tools.jobs.Fire(a.tools.now(), func(b []byte) error {
						if len(b) > 0 {
							return a.play(b)
						}
						return a.tone(800)
					})
				}
				a.audioLock.Unlock()
			}
		}
	}
}
