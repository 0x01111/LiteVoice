package reminder

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"xiaoya/internal/conversation"
)

var Zone = time.FixedZone("UTC+8", 8*3600)

type alarm struct {
	ID    int
	When  time.Time
	Daily bool
	Label string
}
type Agenda struct {
	dir     string
	mu      sync.Mutex
	loaded  bool
	entries []alarm
}

func (g *Agenda) file(id int) string { return filepath.Join(g.dir, fmt.Sprintf("alarm-%d.pcm", id)) }

func (g *Agenda) load() error {
	if g.loaded {
		return nil
	}
	b, e := os.ReadFile(filepath.Join(g.dir, "alarms.json"))
	if e != nil && !os.IsNotExist(e) {
		return e
	}
	var a []alarm
	if e == nil {
		if e = json.Unmarshal(b, &a); e != nil {
			return e
		}
	}
	g.entries = a
	g.loaded = true
	return nil
}

func (g *Agenda) save(a []alarm) error {
	b, e := json.Marshal(a)
	if e != nil {
		return e
	}
	p := filepath.Join(g.dir, "alarms.json")
	if e = os.WriteFile(p+".tmp", b, 0600); e != nil {
		return e
	}
	if e = os.Rename(p+".tmp", p); e != nil {
		return e
	}
	g.entries = a
	return nil
}

func (g *Agenda) Due(now time.Time) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.load() != nil {
		return false
	}
	for _, v := range g.entries {
		if !v.When.After(now) {
			return true
		}
	}
	return false
}

func (g *Agenda) Fire(now time.Time, speak func([]byte) error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.load() != nil {
		return
	}
	for i, v := range g.entries {
		if v.When.After(now) {
			continue
		}
		if now.Sub(v.When) < 10*time.Minute {
			b, _ := os.ReadFile(g.file(v.ID))
			if speak(b) != nil {
				fmt.Println("alarm playback failed", v.ID)
				return
			}
		}
		fmt.Println("alarm processed", v.ID)
		a := append([]alarm(nil), g.entries...)
		if v.Daily {
			v.When = v.When.Add((now.Sub(v.When)/(24*time.Hour) + 1) * 24 * time.Hour)
			a[i] = v
		} else {
			a = append(a[:i], a[i+1:]...)
		}
		if g.save(a) == nil && !v.Daily {
			os.Remove(g.file(v.ID))
		}
		return
	}
}

func (v alarm) describe() string {
	stamp := v.When.In(Zone).Format("1月2日15点04分05秒")
	if v.Daily {
		stamp = v.When.In(Zone).Format("每天15点04分")
	}
	return fmt.Sprintf("%d号，%s，%s。", v.ID, stamp, v.Label)
}

func (g *Agenda) List() string {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.load() != nil {
		return "读取提醒失败。"
	}
	if len(g.entries) == 0 {
		return "目前没有提醒。"
	}
	var b strings.Builder
	for _, v := range g.entries {
		b.WriteString(v.describe())
	}
	return b.String()
}

var number = "(" + conversation.NumberPattern + ")"
var relative = regexp.MustCompile("^" + number + "(秒钟|秒|分钟|小时|个小时)(?:以|之)?后(提醒我|提醒|叫我起床|叫醒我|叫我|的闹钟|闹钟|的计时器)(.*)$")
var absolute = regexp.MustCompile("^(今天|明天|每天|后天)?(凌晨|清晨|早上|早晨|上午|中午|下午|晚上|晚间|今晚|明晚)?" + number + "(?:点钟|点|时|:|[.。．])(半|整|" + conversation.NumberPattern + ")?分?(提醒我|提醒|叫我起床|叫醒我|叫我|的闹钟|闹钟|起床)(.*)$")
var cancelAlarm = regexp.MustCompile("^(?:取消|删除)(?:第)?" + number + "(?:号|个)?(?:的)?(?:提醒|闹钟)$")

func parseAlarm(q string, now time.Time) (alarm, string) {
	var v alarm
	for _, suffix := range []string{"英语怎么说", "怎么说", "如何翻译", "是什么意思", "翻译成英文", "可以吗", "怎么设置"} {
		if strings.HasSuffix(q, suffix) {
			return v, ""
		}
	}
	q = strings.NewReplacer("半个小时后", "30分钟后", "半小时后", "30分钟后").Replace(q)
	for _, p := range []string{"设置一个", "设置", "定一个", "定个", "设一个", "设个"} {
		if strings.HasPrefix(q, p) {
			q = strings.TrimPrefix(q, p)
			break
		}
	}
	var action string
	if m := relative.FindStringSubmatch(q); m != nil {
		n := conversation.Number(m[1])
		unit := map[string]time.Duration{"秒": time.Second, "秒钟": time.Second, "分钟": time.Minute, "小时": time.Hour, "个小时": time.Hour}[m[2]]
		if n < 1 || n > int(7*24*time.Hour/unit) {
			return v, "请设置七天以内的提醒。"
		}
		v.When = now.Add(time.Duration(n) * unit)
		action, v.Label = m[3], m[4]
	} else if m := absolute.FindStringSubmatch(q); m != nil {
		h, mi := conversation.Number(m[3]), 0
		switch m[4] {
		case "半":
			mi = 30
		case "整", "":
		default:
			mi = conversation.Number(m[4])
		}
		if h < 0 || h > 23 || mi < 0 || mi > 59 {
			return v, "时间无效，请再说一次。"
		}
		// An unqualified bedtime like "11.30提醒我睡觉" means evening.
		bedtime := m[2] == "" && h >= 6 && h <= 11 && (strings.Contains(m[6], "睡觉") || strings.Contains(m[6], "上床") || strings.Contains(m[6], "就寝"))
		if m[2] == "明晚" {
			m[1] = "明天"
			m[2] = "晚上"
		}
		if m[2] == "今晚" {
			m[1] = "今天"
			m[2] = "晚上"
		}
		if bedtime || m[2] == "下午" || m[2] == "晚上" || m[2] == "晚间" || m[2] == "中午" && h <= 5 {
			if h < 12 {
				h += 12
			}
		}
		if (m[2] == "凌晨" || m[2] == "晚上") && h == 12 {
			h = 0
		}
		v.Daily = m[1] == "每天"
		v.When = time.Date(now.Year(), now.Month(), now.Day(), h, mi, 0, 0, Zone)
		switch m[1] {
		case "明天":
			v.When = v.When.AddDate(0, 0, 1)
		case "后天":
			v.When = v.When.AddDate(0, 0, 2)
		default:
			if !v.When.After(now) {
				if m[1] == "今天" {
					return alarm{}, "今天这个时间已经过了。"
				}
				v.When = v.When.AddDate(0, 0, 1)
			}
		}
		action, v.Label = m[5], m[6]
	} else {
		return v, ""
	}
	if v.Label == "" {
		v.Label = "时间到了"
		if strings.Contains(action, "起床") || action == "叫醒我" {
			v.Label = "该起床了"
		}
	}
	if len([]rune(v.Label)) > 32 || conversation.Sensitive(v.Label) {
		return alarm{}, "请用三十二字以内、不含敏感信息的提醒内容。"
	}
	return v, ""
}

func (g *Agenda) Request(synthesize func(string) ([]byte, error), q string, now time.Time) string {
	cancel := cancelAlarm.FindStringSubmatch(q)
	v, r := parseAlarm(q, now)
	if r != "" {
		return r
	}
	if cancel == nil && v.When.IsZero() && alarmIntent.MatchString(q) && !strings.Contains(q, "怎么") && !strings.Contains(q, "翻译") && !strings.Contains(q, "意思") {
		return "没有设置成功。请说清时间，例如，晚上十一点半提醒我睡觉。"
	}
	if cancel == nil && v.When.IsZero() {
		return ""
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.load() != nil {
		return "读取提醒失败。"
	}
	if cancel != nil {
		for i, x := range g.entries {
			if x.ID == conversation.Number(cancel[1]) {
				list := append([]alarm(nil), g.entries...)
				if g.save(append(list[:i], list[i+1:]...)) != nil {
					return "取消失败。"
				}
				os.Remove(g.file(x.ID))
				return fmt.Sprintf("已取消%d号提醒。", x.ID)
			}
		}
		return "没有找到这个编号。"
	}
	used := map[int]bool{}
	for _, x := range g.entries {
		if x.When.Equal(v.When) && x.Daily == v.Daily && x.Label == v.Label {
			return "已存在：" + x.describe()
		}
		used[x.ID] = true
	}
	if len(used) >= 8 {
		return "已有八条提醒，请先取消不需要的提醒。"
	}
	v.ID = 1
	for used[v.ID] {
		v.ID++
	}
	b, e := synthesize("叮咚，" + v.Label + "。")
	if e != nil || len(b) > 768000 {
		return "语音合成失败，未设置提醒。"
	}
	if os.WriteFile(g.file(v.ID), b, 0600) != nil || g.save(append(g.entries, v)) != nil {
		os.Remove(g.file(v.ID))
		return "保存失败，未设置提醒。"
	}
	fmt.Println("alarm saved", v.ID, v.When.In(Zone).Format("15:04:05"))
	return "已设置" + v.describe()
}

var alarmIntent = regexp.MustCompile(`^(?:明天|今天|每天|今晚|明晚|晚上|下午|早上|上午|设置|设个|定个|[0-9一二两三四五六七八九十]).*(?:提醒我|叫我起床|闹钟)`)

func New(dir string) *Agenda { return &Agenda{dir: dir} }

func (g *Agenda) Empty() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.load() == nil && len(g.entries) == 0
}
