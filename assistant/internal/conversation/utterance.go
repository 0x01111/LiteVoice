package conversation

import (
	"regexp"
	"strconv"
	"strings"
)

var private = regexp.MustCompile(`(?i)密码|密钥|验证码|身份证|银行卡|住址|手机号|病历|口令|password|secret|api.?key|token|sk-|[0-9]{7,}`)

func Sensitive(text string) bool { return private.MatchString(text) }

const NumberPattern = "[零〇一二两三四五六七八九十百0-9]+"

func Number(s string) int {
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
