package telegram

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestGetMemberStatus(t *testing.T) {
	cases := []struct {
		result string
		want   MemberStatus
		admin  bool
		inChat bool
	}{
		{`{"status":"creator"}`, StatusCreator, true, true},
		{`{"status":"administrator"}`, StatusAdministrator, true, true},
		{`{"status":"member","tag":"3"}`, StatusMember, false, true},
		{`{"status":"restricted","is_member":true}`, StatusMember, false, true},
		{`{"status":"restricted","is_member":false}`, StatusLeft, false, false},
		{`{"status":"left"}`, StatusLeft, false, false},
		{`{"status":"kicked"}`, StatusKicked, false, false},
	}
	for _, tc := range cases {
		client, body, path := capturingClient(http.StatusOK, `{"ok":true,"result":`+tc.result+`}`)
		got, err := client.GetMemberStatus(context.Background(), -100, 7)
		if err != nil {
			t.Fatalf("%s: %v", tc.result, err)
		}
		if got != tc.want || got.IsAdmin() != tc.admin || got.InChat() != tc.inChat {
			t.Errorf("%s: got %q (admin %v, in chat %v)", tc.result, got, got.IsAdmin(), got.InChat())
		}
		if !strings.HasSuffix(*path, "/getChatMember") || !strings.Contains(*body, `"user_id":7`) {
			t.Errorf("request %s %s", *path, *body)
		}
	}
}

func TestGetMemberStatusError(t *testing.T) {
	client := fakeClient(http.StatusBadRequest, `{"ok":false,"error_code":400,"description":"Bad Request: chat not found"}`, nil)
	if _, err := client.GetMemberStatus(context.Background(), -100, 7); err == nil {
		t.Error("want an error")
	}
}

func TestSetChatAdminCommands(t *testing.T) {
	client, body, path := capturingClient(http.StatusOK, okBody)
	if err := client.SetChatAdminCommands(context.Background(), []Command{{Command: "stats", Description: "x"}}, -100); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(*path, "/setMyCommands") || !strings.Contains(*body, `"scope":{"chat_id":-100,"type":"chat_administrators"}`) {
		t.Errorf("request %s %s", *path, *body)
	}
}

func TestSetChatCommands(t *testing.T) {
	client, body, path := capturingClient(http.StatusOK, okBody)
	if err := client.SetChatCommands(context.Background(), []Command{{Command: "help", Description: "x"}}, 7); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(*path, "/setMyCommands") || !strings.Contains(*body, `"scope":{"chat_id":7,"type":"chat"}`) {
		t.Errorf("request %s %s", *path, *body)
	}
}

func TestDeleteCommands(t *testing.T) {
	client, body, path := capturingClient(http.StatusOK, okBody)
	if err := client.DeleteCommands(context.Background(), "all_group_chats"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(*path, "/deleteMyCommands") || !strings.Contains(*body, `"scope":{"type":"all_group_chats"}`) {
		t.Errorf("request %s %s", *path, *body)
	}
}

func TestRevokeInviteLink(t *testing.T) {
	client, body, path := capturingClient(http.StatusOK, `{"ok":true,"result":{}}`)
	if err := client.RevokeInviteLink(context.Background(), -100, "https://t.me/+x"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(*path, "/revokeChatInviteLink") || !strings.Contains(*body, `"invite_link":"https://t.me/+x"`) {
		t.Errorf("request %s %s", *path, *body)
	}
}

func TestSendKeyboard(t *testing.T) {
	client, body, _ := capturingClient(http.StatusOK, okBody)
	rows := [][]Button{{{Text: "P", URL: ProfileURL(42)}}, {{Text: "1", Data: "room:1"}}}
	if err := client.SendKeyboard(context.Background(), 7, "Zimmer?", rows); err != nil {
		t.Fatal(err)
	}
	want := `"reply_markup":{"inline_keyboard":[[{"text":"P","url":"tg://user?id=42"}],[{"text":"1","callback_data":"room:1"}]]}`
	if !strings.Contains(*body, want) {
		t.Errorf("got %s, want it to contain %s", *body, want)
	}
	if strings.Contains(*body, "parse_mode") {
		t.Errorf("keyboard messages are plain text: %s", *body)
	}
}

func TestSetMemberTag(t *testing.T) {
	client, body, path := capturingClient(http.StatusOK, okBody)
	if err := client.SetMemberTag(context.Background(), -100, 7, "3"); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(*path, "/setChatMemberTag") || !strings.Contains(*body, `"tag":"3"`) {
		t.Errorf("request %s %s", *path, *body)
	}
}

func TestCreateJoinRequestLink(t *testing.T) {
	client, body, _ := capturingClient(http.StatusOK, `{"ok":true,"result":{"invite_link":"https://t.me/+xyz","creates_join_request":true}}`)
	expire := time.Unix(1800000000, 0)
	link, err := client.CreateJoinRequestLink(context.Background(), -100, "Onboarding 7", expire)
	if err != nil {
		t.Fatal(err)
	}
	if link != "https://t.me/+xyz" {
		t.Errorf("link %q", link)
	}
	for _, want := range []string{`"creates_join_request":true`, `"expire_date":1800000000`, `"name":"Onboarding 7"`} {
		if !strings.Contains(*body, want) {
			t.Errorf("payload %s lacks %s", *body, want)
		}
	}
	// member_limit can't be combined with creates_join_request.
	if strings.Contains(*body, "member_limit") {
		t.Errorf("payload sets member_limit: %s", *body)
	}
}

func TestCreateJoinRequestLinkEmpty(t *testing.T) {
	client := fakeClient(http.StatusOK, `{"ok":true,"result":{}}`, nil)
	if _, err := client.CreateJoinRequestLink(context.Background(), -100, "x", time.Now()); err == nil {
		t.Error("want an error for a response without a link")
	}
}

func TestSetWebhook(t *testing.T) {
	client, body, _ := capturingClient(http.StatusOK, okBody)
	err := client.SetWebhook(context.Background(), "https://x/api/webhook", "s3cret", []string{"message", "callback_query"})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"secret_token":"s3cret"`, `"allowed_updates":["message","callback_query"]`} {
		if !strings.Contains(*body, want) {
			t.Errorf("payload %s lacks %s", *body, want)
		}
	}
}

func TestButtonStyleAndDisabled(t *testing.T) {
	client, body, path := capturingClient(http.StatusOK, okBody)
	rows := [][]Button{{
		{Text: "OK", Data: "approve:1", Style: StyleSuccess},
		{Text: "Erledigt", Disabled: &DisabledButton{}},
	}}
	if err := client.EditKeyboard(context.Background(), 7, 9, rows); err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(*path, "/editMessageReplyMarkup") {
		t.Errorf("path %s", *path)
	}
	want := `"inline_keyboard":[[{"text":"OK","callback_data":"approve:1","style":"success"},{"text":"Erledigt","disabled":{}}]]`
	if !strings.Contains(*body, want) || !strings.Contains(*body, `"message_id":9`) {
		t.Errorf("got %s, want it to contain %s", *body, want)
	}
}

func TestGetMember(t *testing.T) {
	client, _, path := capturingClient(http.StatusOK, `{"ok":true,"result":{"status":"member","user":{"id":7,"first_name":"Anna","last_name":"B","username":"anna"}}}`)
	m, err := client.GetMember(context.Background(), -100, 7)
	if err != nil {
		t.Fatal(err)
	}
	if m.Role() != StatusMember || m.User.Name() != "Anna B" || m.User.Username != "anna" {
		t.Errorf("got %+v, user %+v", m, m.User)
	}
	if !strings.HasSuffix(*path, "/getChatMember") {
		t.Errorf("path %s", *path)
	}
}
