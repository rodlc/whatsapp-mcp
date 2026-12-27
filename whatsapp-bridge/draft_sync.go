package main

import (
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"time"

	"go.mau.fi/whatsmeow"
	waBinary "go.mau.fi/whatsmeow/binary"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"google.golang.org/protobuf/proto"
)

// WhatsApp Web's enable_sync_for_draft_messages, by its numeric code.
const draftSyncProp = "29314"

func buildDraftSyncMessage(chat, alt types.JID, text string, editedAt time.Time) *waE2E.Message {
	sync := &waE2E.DraftMessageSync{
		ChatJID:         proto.String(chat.String()),
		EditTimestampMS: proto.Int64(editedAt.UnixMilli()),
	}
	if !alt.IsEmpty() {
		sync.AltChatJID = proto.String(alt.String())
	}
	if text == "" {
		sync.Action = waE2E.DraftMessageSync_CLEAR.Enum()
		sync.ClearReason = waE2E.DraftMessageSync_USER_CLEARED.Enum()
	} else {
		sync.Action = waE2E.DraftMessageSync_SET.Enum()
		sync.Draft = &waE2E.Message{Conversation: proto.String(text)}
	}
	return &waE2E.Message{ProtocolMessage: &waE2E.ProtocolMessage{
		Type:             waE2E.ProtocolMessage_DRAFT_MESSAGE_SYNC.Enum(),
		DraftMessageSync: sync,
	}}
}

func findServerProp(node *waBinary.Node, code string) (value string, total int) {
	props := node.GetChildByTag("props")
	for _, prop := range props.GetChildrenByTag("prop") {
		total++
		if attrs := prop.AttrGetter(); attrs.OptionalString("config_code") == code {
			value = attrs.OptionalString("config_value")
		}
	}
	return
}

// alternateJID returns the chat's other address: phone number for a LID, LID for a phone number.
func (b *Bridge) alternateJID(ctx context.Context, chat types.JID) types.JID {
	var alt types.JID
	switch chat.Server {
	case types.DefaultUserServer:
		alt, _ = b.client.Store.LIDs.GetLIDForPN(ctx, chat)
	case types.HiddenUserServer:
		alt, _ = b.client.Store.LIDs.GetPNForLID(ctx, chat)
	}
	return alt.ToNonAD()
}

func (b *Bridge) logDraftSync(sync *waE2E.DraftMessageSync) {
	if sync == nil {
		return
	}
	text := sync.GetDraft().GetConversation() + sync.GetDraft().GetExtendedTextMessage().GetText()
	log.Printf("draft_sync: received %s for %s (alt %s), %d characters",
		sync.GetAction(), sync.GetChatJID(), sync.GetAltChatJID(), len([]rune(text)))
}

func (s *Server) handleDraftSyncStatus(w http.ResponseWriter, r *http.Request) {
	if !s.bridge.IsConnected() {
		writeJSON(w, http.StatusServiceUnavailable, errorResponse{Error: "bridge not connected"})
		return
	}
	node, err := s.bridge.client.DangerousInternals().SendIQ(r.Context(), whatsmeow.DangerousInfoQuery{
		Namespace: "abt",
		Type:      whatsmeow.DangerousInfoQueryType("get"),
		To:        types.ServerJID,
		Content:   []waBinary.Node{{Tag: "props", Attrs: waBinary.Attrs{"protocol": "1"}}},
		Timeout:   20 * time.Second,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "settings query failed", Details: err.Error()})
		return
	}
	value, total := findServerProp(node, draftSyncProp)
	writeJSON(w, http.StatusOK, map[string]any{"value": value, "present": value != "", "props_received": total})
}

type createWhatsAppDraftRequest struct {
	ChatJID string `json:"chat_jid"`
	Text    string `json:"text"` // empty clears the chat's draft
}

// handleCreateWhatsAppDraft addresses the draft to the user's own phone, never to the chat's contact.
func (s *Server) handleCreateWhatsAppDraft(w http.ResponseWriter, r *http.Request) {
	var req createWhatsAppDraftRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<17)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "invalid JSON body", Details: err.Error()})
		return
	}
	chat, err := types.ParseJID(req.ChatJID)
	if err != nil || chat.User == "" {
		writeJSON(w, http.StatusBadRequest, errorResponse{Error: "valid chat_jid required"})
		return
	}
	if !s.bridge.IsConnected() {
		writeJSON(w, http.StatusServiceUnavailable, errorResponse{Error: "bridge not connected"})
		return
	}
	chat = chat.ToNonAD()
	alt := s.bridge.alternateJID(r.Context(), chat)
	resp, err := s.bridge.client.SendPeerMessage(r.Context(), buildDraftSyncMessage(chat, alt, req.Text, time.Now()))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errorResponse{Error: "draft sync failed", Details: err.Error()})
		return
	}
	display, _ := s.resolveRecipient(r.Context(), chat.String())
	writeJSON(w, http.StatusOK, map[string]any{
		"chat_jid": chat.String(), "alt_chat_jid": alt.String(), "chat_display": display,
		"peer_message_id": resp.ID, "cleared": req.Text == "",
	})
}
