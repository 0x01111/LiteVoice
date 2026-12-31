package speech

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
)

// Only fixed public phrases are eligible. Never persist free-form answers.
func FixedPhrase(s string) bool {
	switch s {
	case "蓝牙已开启。", "蓝牙已关闭。", "目前没有提醒。", "还没有这类记忆。", "已取消。", "已记住，重新唤醒后也可以问我。", "已忘记这条内容。", "已清空全部记忆。", "已删除最近一条明确保存的记忆。", "没有找到这个编号。", "没有找到匹配的记忆。", "叮咚，时间到了。", "叮咚，该起床了。", "本次对话不会生成摘要。":
		return true
	}
	return false
}

func cachePath(dir, prefix, text string) string {
	if dir == "" || !FixedPhrase(text) {
		return ""
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%x.pcm", prefix, sha256.Sum256([]byte(text))))
}

func readCache(path string) ([]byte, bool) {
	if path == "" {
		return nil, false
	}
	b, e := os.ReadFile(path)
	if e == nil && len(b) >= 4800 && len(b) <= 288000 && len(b)%2 == 0 {
		return b, true
	}
	return nil, false
}

func writeCache(path, dir string, b []byte) {
	if path != "" && len(b) >= 4800 && len(b) <= 288000 && os.MkdirAll(dir, 0700) == nil {
		if os.WriteFile(path+".tmp", b, 0600) == nil {
			_ = os.Rename(path+".tmp", path)
		}
	}
}
