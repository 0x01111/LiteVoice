package main

import (
	"regexp"
	"strings"
)

// Read existing explicit notes without migrating or rewriting unrelated facts.
var introduction = regexp.MustCompile(`^(?:我叫|我的名字是|我的姓名是|我的名字叫|以后叫我|叫我)[，,:： ]*([\p{Han}]{2,8}|[a-zA-Z]{2,24})$`)

func statedName(text string) string {
	v := strings.Trim(text, " ，。！!?.？")
	parts := introduction.FindStringSubmatch(v)
	if len(parts) != 2 || private.MatchString(v) {
		return ""
	}
	name := parts[1]
	for _, word := range []string{"什么", "谁", "吗", "怎么", "帮我", "一下", "是不是", "告诉", "起来", "起床", "以后", "记住", "你", "时候", "说话"} {
		if strings.Contains(name, word) {
			return ""
		}
	}
	return name
}
func savedName(l library) string {
	for i := len(l.Notes) - 1; i >= 0; i-- {
		n := l.Notes[i]
		if n.Kind == "摘要" {
			continue
		}
		if v := statedName(n.Text); v != "" {
			return v
		}
		if first, _, ok := strings.Cut(strings.ReplaceAll(n.Text, ",", "，"), "，"); ok && strings.HasPrefix(first, "我叫") {
			if v := statedName(first); v != "" {
				return v
			}
		}
	}
	return ""
}

func familyMatch(q, text string) bool {
	q = strings.ToLower(q)
	for _, k := range []string{"家人", "家庭", "我家有", "家里有", "一家人", "family"} {
		if strings.Contains(q, k) {
			return true
		}
	}
	keys := []string{"孩子", "儿子", "小孩", "小朋友", "幼儿园", "男孩", "宝宝", "亲子", "child", "kid", "my son", "kindergarten"}
	if strings.Contains(text, "妻子") {
		keys = []string{"妻子", "太太", "爱人", "老婆", "媳妇", "wife", "spouse"}
	}
	for _, k := range keys {
		if strings.Contains(q, k) {
			return true
		}
	}
	return false
}
