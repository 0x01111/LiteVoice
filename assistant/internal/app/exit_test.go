package app

import (
	"testing"
)

func TestExitPhrases(t *testing.T) {
	for _, q := range []string{"结束对话。", "好了！", "小雅，先这样吧。", "好，拜拜", "没事了，谢谢你。", "先不聊了", "退下吧", "请结束聊天", "晚安", "嗯，不用了", "Goodbye.", "Stop listening.", "Bye-bye!", "That’s all, thank you."} {
		if !endConversation(q) {
			t.Errorf("missed %q", q)
		}
	}
	for _, q := range []string{"好了，继续讲", "再见用英语怎么说？", "不要结束对话", "没事了吧？", "好了？", "小雅，讲个晚安故事", "再聊一会", "不用了，换一个", "我还没说完", "好的", "谢谢", "How do I say goodbye?", "What does bye mean", "记住我喜欢说拜拜"} {
		if endConversation(q) {
			t.Errorf("unexpected exit %q", q)
		}
	}
}
