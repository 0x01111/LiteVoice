package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

var audioLock sync.Mutex
var deviceTools *toolbox

type toolbox struct {
	weatherKey string
	jobs       *agenda
	command    func(string, ...string) (string, error)
	now        func() time.Time
}

var zone = time.FixedZone("UTC+8", 8*3600)

func deviceNow() time.Time { return time.Now().In(zone) }
func execute(binary string, args ...string) (string, error) {
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	b, e := exec.CommandContext(c, binary, args...).Output()
	return string(b), e
}
func makeTools() *toolbox {
	key, _ := os.ReadFile("amap.key")
	return &toolbox{weatherKey: strings.TrimSpace(string(key)), jobs: &agenda{dir: "."}, command: execute, now: deviceNow}
}

var percentage = regexp.MustCompile(`\[([0-9]+)%\]`)

var volumeMu sync.Mutex

func (t *toolbox) volume(delta, target int) string {
	n, msg := t.masterLevel(delta, target)
	if msg != "" {
		return msg
	}
	return fmt.Sprintf("当前音量百分之%d。", n)
}
func (t *toolbox) masterLevel(delta, target int) (int, string) {
	volumeMu.Lock()
	defer volumeMu.Unlock()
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

var cnNum = regexp.MustCompile("[零〇一二两三四五六七八九十百0-9]+")

func num(s string) int {
	if s == "" {
		return -1
	}
	if v, e := strconv.Atoi(s); e == nil {
		return v
	}
	if s == "一百" {
		return 100
	}
	s = strings.NewReplacer("两", "二", "〇", "零").Replace(s)
	val := 0
	for _, r := range s {
		if r == '十' {
			if val == 0 {
				val = 1
			}
			val *= 10
			continue
		}
		i := strings.IndexRune("零一二三四五六七八九", r)
		if i < 0 {
			return -1
		}
		if strings.Contains(s, "十") {
			val += i / 3
		} else {
			val = val*10 + i/3
		}
	}
	return val
}

var setVolume = regexp.MustCompile(`^(?:把|将)?(?:音量|声音)(?:调到|调成|设置为|设为|调至|调为|设置成|调整到|调节到|设置到)?(?:百分之)?(` + cnNum.String() + `)%?$`)

func (t *toolbox) direct(a api, text string) string {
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
		return t.jobs.list()
	}
	if v := setVolume.FindStringSubmatch(q); v != nil {
		return t.volume(0, num(v[1]))
	}
	if reply := t.weather(q); reply != "" {
		return reply
	}
	return t.jobs.request(a, q, t.now())
}

// Only read-only, no-argument tools can be selected by the model.
var reads = map[string]string{"speaker_status": "查询这台小雅音箱的音量、蓝牙、无线网络和当前时间", "list_reminders": "查询已设置的提醒和闹钟", "read_memory": "仅在用户明确要求查看已保存记忆时使用"}

func schemas() []any {
	var a []any
	for k, d := range reads {
		a = append(a, map[string]any{"type": "function", "function": map[string]any{"name": k, "description": d, "parameters": map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}}})
	}
	return a
}
func (t *toolbox) lookup(name, q string) string {
	switch name {
	case "speaker_status":
		return t.status()
	case "list_reminders":
		return t.jobs.list()
	case "read_memory":
		if memories != nil && (strings.Contains(q, "记忆") || strings.Contains(q, "记住")) {
			r, _ := memories.command(new(session), "查看记忆")
			return r
		}
	}
	return "请直接说查看记忆、查询设备状态或查看提醒。"
}
func runScheduler(t *toolbox) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			if t.jobs.due(t.now()) {
				audioLock.Lock()
				if owner() {
					t.jobs.fire(t.now(), func(b []byte) error {
						if len(b) > 0 {
							return play(b)
						}
						return tone(800)
					})
				}
				audioLock.Unlock()
			}
		}
	}
}

// Run with isolated data, leaving the active agenda and mixer unchanged.
func checkTools(a api) error {
	dir, e := os.MkdirTemp(".", "check-tools-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	t := makeTools()
	t.jobs.dir = dir
	deviceTools = t
	fmt.Println(t.status())
	p, e := os.ReadFile("demo.pcm")
	if e != nil {
		return e
	}
	b, e := a.answer(p)
	if e != nil {
		return e
	}
	if e = play(b); e != nil {
		return e
	}
	v := t.direct(a, "五秒后提醒我测试完成")
	if !strings.HasPrefix(v, "已设置") {
		return fmt.Errorf("test reminder not created")
	}
	g := agenda{dir: dir}
	for i := 0; i < 10 && !g.due(deviceNow()); i++ {
		time.Sleep(time.Second)
	}
	ok := false
	g.fire(deviceNow(), func(b []byte) error {
		if len(b) == 0 {
			return fmt.Errorf("empty")
		}
		e := play(b)
		ok = e == nil
		return e
	})
	if !ok || len(g.entries) != 0 {
		return fmt.Errorf("reminder test failed")
	}
	fmt.Println("REMINDER_OK")
	return nil
}

type amapData struct {
	Status, Infocode, Adcode string
	Districts                []struct{ Name, Adcode string }
	Lives                    []struct{ City, Weather, Temperature, Humidity string }
	Forecasts                []struct {
		City  string
		Casts []struct{ Date, Dayweather, Nightweather, Daytemp, Nighttemp string }
	}
}

func (t *toolbox) amap(path string, q url.Values) (v amapData) {
	q.Set("key", t.weatherKey)
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(c, "GET", "https://restapi.amap.com/v3/"+path+"?"+q.Encode(), nil)
	resp, e := client.Do(req)
	if e != nil {
		return
	}
	defer resp.Body.Close()
	if json.NewDecoder(resp.Body).Decode(&v) != nil || v.Status != "1" {
		fmt.Println("weather unavailable", v.Infocode)
		v.Status = ""
	}
	return
}

var weatherAsk = regexp.MustCompile(`^(?:查询一下|查询|查一下|查查|查|看看|告诉我)?(.*?)(?:天气预报|天气如何|天气怎么样|天气怎样|天气|气温多少度|气温多少|多少度|气温|会不会下雨|会下雨吗|下雨吗|要带伞吗)(?:呢|啊|吗)?$`)
var cityName = regexp.MustCompile(`^[\p{Han}]{2,12}$`)
var codeOK = regexp.MustCompile(`^[0-9]{6}$`)

func (t *toolbox) weather(q string) string {
	set := strings.HasPrefix(q, "设置天气城市为")
	m := weatherAsk.FindStringSubmatch(q)
	if !set && m == nil {
		return ""
	}
	var city string
	if set {
		city = strings.TrimPrefix(q, "设置天气城市为")
	} else {
		city = m[1]
	}
	day := 0
	for i, d := range []string{"今天", "明天", "后天", "大后天"} {
		if strings.Contains(q, d) {
			day = i
		}
	}
	city = strings.NewReplacer("大后天", "", "后天", "", "明天", "", "今天", "", "现在", "", "当前", "", "当地", "", "本地", "", "这里", "", "的", "").Replace(city)
	if city != "" && !cityName.MatchString(city) {
		return ""
	}
	if t.weatherKey == "" {
		return "高德天气尚未配置。"
	}
	code := ""
	if city == "" {
		b, _ := os.ReadFile("weather-city")
		code = string(b)
		if !codeOK.MatchString(code) {
			code = "440300"
		}
	} else if city == "深圳" || city == "深圳市" {
		code = "440300"
	} else {
		v := t.amap("config/district", url.Values{"keywords": {city}, "subdistrict": {"0"}})
		for _, d := range v.Districts {
			if d.Name == city || strings.TrimRight(d.Name, "市县区") == city {
				if code != "" && code != d.Adcode {
					return "有多个同名地区，请说完整城市名。"
				}
				code = d.Adcode
			}
		}
	}
	if !codeOK.MatchString(code) {
		return "没能确定地区，请说城市名，比如杭州今天天气怎么样。"
	}
	if set {
		if os.WriteFile("weather-city", []byte(code), 0600) != nil {
			return "保存城市失败。"
		}
		return "天气城市已设为" + city + "。"
	}
	ext := "base"
	if day > 0 || strings.Contains(q, "预报") || strings.Contains(q, "雨") || strings.Contains(q, "伞") {
		ext = "all"
	}
	v := t.amap("weather/weatherInfo", url.Values{"city": {code}, "extensions": {ext}})
	if v.Status == "1" && len(v.Lives) > 0 {
		x := v.Lives[0]
		return fmt.Sprintf("%s现在%s，气温%s摄氏度，湿度百分之%s。", x.City, x.Weather, x.Temperature, x.Humidity)
	}
	if v.Status == "1" && len(v.Forecasts) > 0 {
		f := v.Forecasts[0]
		for _, x := range f.Casts {
			if x.Date == t.now().AddDate(0, 0, day).Format("2006-01-02") {
				return fmt.Sprintf("%s%s白天%s，夜间%s，气温%s到%s摄氏度。", f.City, []string{"今天", "明天", "后天", "大后天"}[day], x.Dayweather, x.Nightweather, x.Nighttemp, x.Daytemp)
			}
		}
	}
	return "高德暂时没有返回这个地区的天气，请稍后再试。"
}
