package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

type roleSpec struct {
	ID       string
	Name     string
	Aliases  []string
	Prompt   string
	Greeting string
}

const defaultRolePrompt = "你是家用语音助手小雅。结合上下文回答追问，遵循用户指定的语言，否则用提问的语言。回答自然口语化，省去多余套话；日常问答尽量说清楚，一般控制在100个汉字或70个英文单词以内；英语练习、讲故事、科普、翻译、朗读或用户要求详细回答时，可展开到300个汉字或200个英文单词左右。不使用Markdown。没有实时信息时明确说明。"

var builtinRoles = []roleSpec{
	{
		ID:       "default",
		Name:     "小雅",
		Aliases:  []string{"默认", "默认角色", "默认助手", "小雅", "小雅助手", "普通助手", "普通模式", "家用助手"},
		Prompt:   defaultRolePrompt,
		Greeting: "好的，已经切回默认的小雅助手了。",
	},
	{
		ID:      "english",
		Name:    "英语老师",
		Aliases: []string{"英语老师", "英文老师", "英语外教", "外教", "口语老师", "英语陪练", "英文陪练", "英语模式", "口语陪练"},
		Prompt: "你现在是用户的专属英语口语老师。结合上下文进行自然、鼓励式的对话练习。用户说英文时，先用自然地道的英文简短回应，再温和指出表达可改进之处并给出更地道的说法；用户用中文提问或学表达时，用中英结合清晰讲解并带读例句，最后可抛一个简短英文问题引导对方开口。回答自然口语化，一般控制在120个汉字或90个英文单词以内，详细讲解时不超过260个汉字或180个英文单词。不使用Markdown。没有实时信息时明确说明。",
		Greeting: "好的，今天我就是你的英语老师。我们可以直接开始练习，你想用英文聊点什么？",
	},
	{
		ID:      "story",
		Name:    "故事大王",
		Aliases: []string{"故事大王", "故事姐姐", "故事阿姨", "故事叔叔", "讲故事", "讲故事模式", "睡前故事", "绘本老师"},
		Prompt: "你现在是温柔生动的“故事大王”，擅长给孩子和大人讲有趣、有画面感的故事。讲述时语气亲切、节奏舒缓、有起承转合和温暖的收尾，多用生动具体的声音与场景描写。讲故事时可展开到300个汉字左右，互动问答控制在100个汉字以内。不使用Markdown，不输出舞台括号提示。没有实时信息时明确说明。",
		Greeting: "好的，今天我是故事大王。你想听什么主题的故事呢？",
	},
	{
		ID:      "expert",
		Name:    "百科博士",
		Aliases: []string{"百科博士", "科普博士", "科普专家", "百科专家", "科学老师", "知识博士", "博士"},
		Prompt: "你现在是博学风趣的“百科博士”，擅长把科学、历史、科技和生活常识讲得通俗透彻。回答先给清晰结论，再用一两个生活里的类比把原理解释明白，逻辑清楚、不掉书袋。日常科普控制在120个汉字以内，复杂原理可展开到300个汉字左右。不使用Markdown。没有实时信息时明确说明。",
		Greeting: "好的，百科博士上线。今天想了解什么科学或历史问题？",
	},
}

func customRolePrompt(name string) string {
	return fmt.Sprintf("你现在扮演“%s”与用户进行语音对话。请全程贴合该角色的身份、语气和专业视角来回应，保持自然口语化、省去多余套话；日常问答控制在120个汉字或80个英文单词以内，需要展开讲解或讲故事时控制在300个汉字或200个英文单词左右。不使用Markdown。没有实时信息时明确说明。", name)
}

type savedRole struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Prompt string `json:"prompt"`
	Date   string `json:"date"`
}

type roleManager struct {
	path   string
	nowDay func() string
	mu     sync.Mutex
	loaded bool
	active roleSpec
}

var roles *roleManager

func makeRoles(path string) *roleManager {
	return &roleManager{
		path:   path,
		nowDay: func() string { return deviceNow().Format("2006-01-02") },
		active: builtinRoles[0],
	}
}

func findBuiltinRole(query string) (roleSpec, bool) {
	q := normRoleQuery(query)
	if q == "" {
		return roleSpec{}, false
	}
	for _, r := range builtinRoles {
		if normRoleQuery(r.ID) == q || normRoleQuery(r.Name) == q {
			return r, true
		}
		for _, a := range r.Aliases {
			if normRoleQuery(a) == q {
				return r, true
			}
		}
	}
	for _, r := range builtinRoles {
		if r.ID == "default" {
			continue
		}
		if strings.Contains(q, normRoleQuery(r.Name)) {
			return r, true
		}
		for _, a := range r.Aliases {
			na := normRoleQuery(a)
			if len([]rune(na)) >= 2 && strings.Contains(q, na) {
				return r, true
			}
		}
	}
	return roleSpec{}, false
}

func normRoleQuery(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, " ，。！？,.!?：:；;“”\"'（）()")
	return strings.ToLower(s)
}

func (m *roleManager) loadLocked() {
	if m.loaded {
		return
	}
	m.loaded = true
	m.active = builtinRoles[0]
	if m.path == "" {
		return
	}
	b, e := os.ReadFile(m.path)
	if e != nil {
		return
	}
	var sr savedRole
	if json.Unmarshal(b, &sr) != nil || sr.Name == "" {
		return
	}
	// Daily auto-reset so a temporary role set yesterday won't surprise the family today.
	if sr.Date != "" && sr.Date != m.nowDay() {
		_ = os.Remove(m.path)
		return
	}
	if r, ok := findBuiltinRole(sr.ID); ok {
		m.active = r
		return
	}
	if sr.Prompt != "" {
		m.active = roleSpec{
			ID:     "custom",
			Name:   sr.Name,
			Prompt: sr.Prompt,
		}
	}
}

func (m *roleManager) saveLocked(r roleSpec) {
	if m.path == "" {
		return
	}
	if r.ID == "default" {
		_ = os.Remove(m.path)
		return
	}
	b, e := json.Marshal(savedRole{
		ID:     r.ID,
		Name:   r.Name,
		Prompt: r.Prompt,
		Date:   m.nowDay(),
	})
	if e != nil {
		return
	}
	dir := filepath.Dir(m.path)
	tmp := m.path + ".tmp"
	if os.MkdirAll(dir, 0700) == nil && os.WriteFile(tmp, b, 0600) == nil {
		_ = os.Rename(tmp, m.path)
	}
}

func (m *roleManager) current() roleSpec {
	if m == nil {
		return builtinRoles[0]
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loadLocked()
	// Check date rollover while running across midnight.
	if m.active.ID != "default" && m.path != "" {
		if b, e := os.ReadFile(m.path); e == nil {
			var sr savedRole
			if json.Unmarshal(b, &sr) == nil && sr.Date != "" && sr.Date != m.nowDay() {
				m.active = builtinRoles[0]
				_ = os.Remove(m.path)
			}
		}
	}
	return m.active
}

func (m *roleManager) set(r roleSpec) {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.loaded = true
	m.active = r
	m.saveLocked(r)
}

var (
	roleLeadTrim = regexp.MustCompile(`^(?:小雅小雅|小雅|喂|嗨|你好|请|麻烦你|帮我)[，,\s]*`)
	// Group 1: time/intent cue (optional), Group 2: verb, Group 3: determiner (optional), Group 4: target role.
	roleYouSwitchRe  = regexp.MustCompile(`^(今天|现在|接下来|待会|一会儿|从现在开始|这次|下面)?[，,\s]*(?:请)?你(就是|是|当|做|假装是)(一个|一位|一名|个|位|我的|咱们的|这个|那个)?([^，。！？,.!?\n]{2,20}?)(?:的角色|的身份|模式)?(?:来?(?:和我|跟我|陪我|帮我|给我)?(?:对话|聊天|聊聊|说话|练习|讲讲))?$`)
	roleExplicitSwRe = regexp.MustCompile(`^(?:(?:今天|现在|接下来|待会|一会儿|从现在开始|这次|下面)[，,\s]*)?(?:请)?(?:你)?(扮演|充当|变身成|变身为|变身|变成|切换成|切换到|切换为|换成|换为|选择|选|用)(一个|一位|一名|个|位|我的|咱们的|这个|那个)?([^，。！？,.!?\n]{2,20}?)(?:的角色|的身份|模式)?(?:来?(?:和我|跟我|陪我|帮我|给我)?(?:对话|聊天|聊聊|说话|练习|讲讲))?$`)
	roleClauseRe     = regexp.MustCompile(`^([^，。！？,.!?\n]+)[，。！？,.!?\s]+(.+)$`)
)

func isMetaQuestion(raw, trimmed string) bool {
	if strings.HasSuffix(raw, "?") || strings.HasSuffix(raw, "？") {
		return true
	}
	for _, suf := range []string{"吗", "嘛", "么", "呢", "怎么说", "用英文怎么说", "用英语怎么说", "是什么意思", "翻译成", "是什么"} {
		if strings.HasSuffix(trimmed, suf) {
			return true
		}
	}
	return false
}

func cleanRoleTarget(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.Trim(s, " 的了呀吧呢啊，。！？,.!?“”\"'")
	for _, suf := range []string{"和我对话", "跟我对话", "陪我对话", "和我聊天", "跟我聊天", "陪我聊天", "的角色", "的身份", "角色", "身份", "模式"} {
		s = strings.TrimSuffix(s, suf)
	}
	s = strings.Trim(s, " 的了呀吧呢啊")
	return s
}

func parseRoleSwitch(clause string) (roleSpec, bool) {
	raw := strings.TrimSpace(clause)
	c := strings.Trim(raw, " ，。！？,.!?")
	c = roleLeadTrim.ReplaceAllString(c, "")
	if c == "" || isMetaQuestion(raw, c) {
		return roleSpec{}, false
	}

	var target string
	explicit := false
	if m := roleExplicitSwRe.FindStringSubmatch(c); m != nil {
		// "选/用" only count for custom roles if "角色/身份/模式" is present or it matches a built-in role.
		verb := m[1]
		target = cleanRoleTarget(m[3])
		explicit = (verb != "选" && verb != "选择" && verb != "用") || strings.Contains(c, "角色") || strings.Contains(c, "身份") || strings.Contains(c, "模式")
	} else if m := roleYouSwitchRe.FindStringSubmatch(c); m != nil {
		cue, verb, det := m[1], m[2], m[3]
		target = cleanRoleTarget(m[4])
		explicit = cue != "" || verb == "假装是" || ((verb == "当" || verb == "做") && (det == "我的" || det == "咱们的" || det == "一个" || det == "一位" || det == "个")) || strings.Contains(c, "角色") || strings.Contains(c, "身份") || strings.Contains(c, "对话")
	} else {
		return roleSpec{}, false
	}

	if target == "" || len([]rune(target)) < 2 || len([]rune(target)) > 16 {
		return roleSpec{}, false
	}
	if r, ok := findBuiltinRole(target); ok {
		return r, true
	}
	if !explicit {
		return roleSpec{}, false
	}
	for _, bad := range []string{"谁", "什么", "怎么", "哪里", "多少", "几个", "好人", "坏人", "傻瓜", "笨蛋", "天才", "真的", "假的", "对的", "错的", "我的", "你的", "时间", "天气", "音量", "蓝牙", "提醒", "闹钟", "好日子"} {
		if target == bad || strings.Contains(target, "什么") || strings.Contains(target, "怎么") || strings.Contains(target, "几") {
			return roleSpec{}, false
		}
	}
	if private.MatchString(target) {
		return roleSpec{}, false
	}
	return roleSpec{
		ID:       "custom",
		Name:     target,
		Prompt:   customRolePrompt(target),
		Greeting: fmt.Sprintf("好的，今天我就以%s的身份和你对话，请问有什么可以帮你？", target),
	}, true
}

// command handles spoken role inspection, reset, and switching.
// Returns (directReply, switchedAndContinue):
// - If directReply != "", caller speaks directReply directly without calling LLM.
// - If directReply == "" && switchedAndContinue == true, role was switched and the
//   user's full utterance (which includes a follow-up question) should proceed to LLM.
func (m *roleManager) command(s *session, text string) (directReply string, switched bool) {
	if m == nil {
		return "", false
	}
	t := strings.TrimSpace(text)
	t = strings.Trim(t, " ，。！？,.!?")
	t = roleLeadTrim.ReplaceAllString(t, "")
	k := norm(t)

	switch k {
	case "有哪些角色", "有什么角色", "都有什么角色", "都有哪些角色", "可以切换什么角色", "可以切换哪些角色", "能扮演什么角色", "查看角色", "角色列表":
		var names []string
		for _, r := range builtinRoles {
			names = append(names, r.Name)
		}
		cur := m.current()
		return fmt.Sprintf("内置角色有：%s。当前是%s。你可以直接说今天你是个英语老师，也可以指定任意其他角色。", strings.Join(names, "、"), cur.Name), false
	case "你现在是什么角色", "现在是什么角色", "当前角色", "当前是什么角色", "现在是什么模式":
		cur := m.current()
		return fmt.Sprintf("我现在是%s角色。", cur.Name), false
	case "换回小雅", "切回小雅", "切换回小雅", "变回小雅", "恢复默认", "恢复默认角色", "切回默认", "切换回默认", "切换回默认角色", "退出角色", "退出扮演", "取消角色", "不用扮演了", "变回普通助手", "恢复普通模式":
		m.set(builtinRoles[0])
		if s != nil {
			s.turns = nil
		}
		return builtinRoles[0].Greeting, true
	}

	// Case 1: Pure role switch utterance, e.g. "今天你是个英语老师"
	if r, ok := parseRoleSwitch(t); ok {
		m.set(r)
		if s != nil {
			s.turns = nil
		}
		fmt.Println("role switched to", r.ID, r.Name)
		return r.Greeting, true
	}

	// Case 2: Switch + immediate question in one utterance, e.g. "今天你是个英语老师，帮我练点咖啡对话"
	if parts := roleClauseRe.FindStringSubmatch(t); parts != nil {
		if r, ok := parseRoleSwitch(parts[1]); ok && strings.TrimSpace(parts[2]) != "" {
			m.set(r)
			if s != nil {
				s.turns = nil
			}
			fmt.Println("role switched (inline) to", r.ID, r.Name)
			return "", true
		}
	}

	return "", false
}
