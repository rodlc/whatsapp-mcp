package main

import (
	"testing"
	"time"

	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

func TestBuildDraftSyncMessage(t *testing.T) {
	chat := types.NewJID("33600000000", types.DefaultUserServer)
	alt := types.NewJID("123456789", types.HiddenUserServer)
	at := time.UnixMilli(1798380998123)

	pm := buildDraftSyncMessage(chat, alt, "Bonjour", at).GetProtocolMessage()

	if pm.GetType() != waE2E.ProtocolMessage_DRAFT_MESSAGE_SYNC {
		t.Fatalf("type = %v", pm.GetType())
	}
	sync := pm.GetDraftMessageSync()
	if sync.GetAction() != waE2E.DraftMessageSync_SET {
		t.Errorf("action = %v", sync.GetAction())
	}
	if sync.GetChatJID() != chat.String() || sync.GetAltChatJID() != alt.String() {
		t.Errorf("chat = %q, alt = %q", sync.GetChatJID(), sync.GetAltChatJID())
	}
	if sync.GetDraft().GetConversation() != "Bonjour" {
		t.Errorf("text = %q", sync.GetDraft().GetConversation())
	}
	if sync.GetEditTimestampMS() != at.UnixMilli() {
		t.Errorf("edited at = %d", sync.GetEditTimestampMS())
	}
}

func TestBuildDraftSyncMessageWithoutTextClears(t *testing.T) {
	chat := types.NewJID("33600000000", types.DefaultUserServer)

	sync := buildDraftSyncMessage(chat, types.EmptyJID, "", time.Now()).GetProtocolMessage().GetDraftMessageSync()

	if sync.GetAction() != waE2E.DraftMessageSync_CLEAR || sync.GetClearReason() != waE2E.DraftMessageSync_USER_CLEARED {
		t.Errorf("action = %v, reason = %v", sync.GetAction(), sync.GetClearReason())
	}
	if sync.Draft != nil || sync.AltChatJID != nil {
		t.Errorf("draft = %v, alt = %v", sync.Draft, sync.AltChatJID)
	}
}

func TestFindServerProp(t *testing.T) {
	node := &waBinary.Node{Tag: "iq", Content: []waBinary.Node{{Tag: "props", Content: []waBinary.Node{
		{Tag: "prop", Attrs: waBinary.Attrs{"config_code": "1", "config_value": "x"}},
		{Tag: "prop", Attrs: waBinary.Attrs{"config_code": "29314", "config_value": "1"}},
	}}}}

	if value, total := findServerProp(node, "29314"); value != "1" || total != 2 {
		t.Errorf("value = %q, total = %d", value, total)
	}
	if value, _ := findServerProp(node, "404"); value != "" {
		t.Errorf("absent prop = %q", value)
	}
}
