package gameplay

import (
	"shiguang/pkg/storage"
	"testing"
)

func TestChatClosedRefusesSend(t *testing.T) {
	e := &Engine{ChatClosed: true}
	err := error(nil)
	if _, err = e.ChatSend(nil, &storage.Role{}, "1-", "hi", 1); !IsRefusal(err) || err.Error() != "聊天已关闭" {
		t.Fatal(err)
	}
	if _, _, err = e.ChatPrivateSend(nil, &storage.Role{ID: 1}, nil, "1019-2", "hi", 1); !IsRefusal(err) || err.Error() != "聊天已关闭" {
		t.Fatal(err)
	}
}
