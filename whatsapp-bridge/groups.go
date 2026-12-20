package main

// Group management endpoints for the local bridge API.
// Adds create-group, set-group-photo, set-group-name and an on-WhatsApp check,
// none of which the upstream bridge exposed.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

type CreateGroupRequest struct {
	Name         string   `json:"name"`
	Participants []string `json:"participants"`
}

type CreateGroupResponse struct {
	Success bool     `json:"success"`
	Message string   `json:"message"`
	JID     string   `json:"jid,omitempty"`
	Name    string   `json:"name,omitempty"`
	Members []string `json:"members,omitempty"`
}

type SetGroupPhotoRequest struct {
	JID       string `json:"jid"`
	ImagePath string `json:"image_path"`
}

type SetGroupNameRequest struct {
	JID  string `json:"jid"`
	Name string `json:"name"`
}

type CheckOnWhatsAppRequest struct {
	Phones []string `json:"phones"`
}

type CheckOnWhatsAppEntry struct {
	Query string `json:"query"`
	JID   string `json:"jid"`
	IsIn  bool   `json:"is_in"`
}

type SimpleResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Detail  string `json:"detail,omitempty"`
}

// toUserJID turns a phone number or JID string into a user JID.
func toUserJID(raw string) (types.JID, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return types.JID{}, fmt.Errorf("empty recipient")
	}
	if strings.Contains(raw, "@") {
		return types.ParseJID(raw)
	}
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, raw)
	if digits == "" {
		return types.JID{}, fmt.Errorf("no digits in %q", raw)
	}
	return types.JID{User: digits, Server: types.DefaultUserServer}, nil
}

func writeJSON(w http.ResponseWriter, status int, body interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(body)
}

func registerGroupRoutes(client *whatsmeow.Client) {
	http.HandleFunc("/api/checkonwhatsapp", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req CheckOnWhatsAppRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request format", http.StatusBadRequest)
			return
		}
		if len(req.Phones) == 0 {
			http.Error(w, "phones is required", http.StatusBadRequest)
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		resp, err := client.IsOnWhatsApp(ctx, req.Phones)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, SimpleResponse{false, "IsOnWhatsApp failed", err.Error()})
			return
		}
		out := make([]CheckOnWhatsAppEntry, 0, len(resp))
		for _, item := range resp {
			out = append(out, CheckOnWhatsAppEntry{
				Query: item.Query,
				JID:   item.JID.String(),
				IsIn:  item.IsIn,
			})
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"success": true, "results": out})
	})

	http.HandleFunc("/api/creategroup", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req CreateGroupRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request format", http.StatusBadRequest)
			return
		}
		if strings.TrimSpace(req.Name) == "" {
			http.Error(w, "name is required", http.StatusBadRequest)
			return
		}
		if !client.IsConnected() {
			writeJSON(w, http.StatusInternalServerError, CreateGroupResponse{Success: false, Message: "Not connected to WhatsApp"})
			return
		}

		selfUser := ""
		if client.Store != nil && client.Store.ID != nil {
			selfUser = client.Store.ID.User
		}

		seen := map[string]bool{}
		jids := make([]types.JID, 0, len(req.Participants))
		for _, p := range req.Participants {
			jid, err := toUserJID(p)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, CreateGroupResponse{Success: false, Message: fmt.Sprintf("bad participant %q: %v", p, err)})
				return
			}
			if jid.User == selfUser || seen[jid.User] {
				continue // server adds the creator implicitly
			}
			seen[jid.User] = true
			jids = append(jids, jid)
		}
		if len(jids) == 0 {
			writeJSON(w, http.StatusBadRequest, CreateGroupResponse{Success: false, Message: "no participants after dedupe"})
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		info, err := client.CreateGroup(ctx, whatsmeow.ReqCreateGroup{
			Name:         req.Name,
			Participants: jids,
		})
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, CreateGroupResponse{Success: false, Message: fmt.Sprintf("CreateGroup failed: %v", err)})
			return
		}
		members := make([]string, 0, len(info.Participants))
		for _, p := range info.Participants {
			entry := p.JID.String()
			if p.Error != 0 {
				entry = fmt.Sprintf("%s (error %d)", entry, p.Error)
			}
			members = append(members, entry)
		}
		writeJSON(w, http.StatusOK, CreateGroupResponse{
			Success: true,
			Message: "group created",
			JID:     info.JID.String(),
			Name:    info.Name,
			Members: members,
		})
	})

	http.HandleFunc("/api/setgroupphoto", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req SetGroupPhotoRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request format", http.StatusBadRequest)
			return
		}
		jid, err := types.ParseJID(req.JID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, SimpleResponse{false, "bad group JID", err.Error()})
			return
		}
		data, err := os.ReadFile(req.ImagePath)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, SimpleResponse{false, "cannot read image", err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		pictureID, err := client.SetGroupPhoto(ctx, jid, data)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, SimpleResponse{false, "SetGroupPhoto failed", err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, SimpleResponse{true, "group photo set", pictureID})
	})

	http.HandleFunc("/api/setgroupname", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req SetGroupNameRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request format", http.StatusBadRequest)
			return
		}
		jid, err := types.ParseJID(req.JID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, SimpleResponse{false, "bad group JID", err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		if err := client.SetGroupName(ctx, jid, req.Name); err != nil {
			writeJSON(w, http.StatusInternalServerError, SimpleResponse{false, "SetGroupName failed", err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, SimpleResponse{true, "group name set", req.Name})
	})

	http.HandleFunc("/api/groupinfo", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			JID string `json:"jid"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request format", http.StatusBadRequest)
			return
		}
		jid, err := types.ParseJID(req.JID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, SimpleResponse{false, "bad group JID", err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()
		info, err := client.GetGroupInfo(ctx, jid)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, SimpleResponse{false, "GetGroupInfo failed", err.Error()})
			return
		}
		parts := make([]string, 0, len(info.Participants))
		for _, p := range info.Participants {
			entry := p.JID.String()
			if p.PhoneNumber.User != "" {
				entry = p.PhoneNumber.String()
			}
			parts = append(parts, entry)
		}
		pic := ""
		if pp, err := client.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{}); err == nil && pp != nil {
			pic = pp.ID
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"success":      true,
			"jid":          info.JID.String(),
			"name":         info.Name,
			"topic":        info.Topic,
			"owner":        info.OwnerJID.String(),
			"created":      info.GroupCreated.Format(time.RFC3339),
			"participants": parts,
			"count":        len(parts),
			"picture_id":   pic,
		})
	})

	// Remove (or add/promote/demote) participants. Targets are given as phone numbers and are
	// resolved against the group's CURRENT member list, so we only ever act on JIDs the server
	// actually reports as members. Unmatched targets are reported, never guessed at.
	http.HandleFunc("/api/updateparticipants", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var req struct {
			JID     string   `json:"jid"`
			Action  string   `json:"action"`
			Targets []string `json:"targets"`
			DryRun  bool     `json:"dry_run"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, "Invalid request format", http.StatusBadRequest)
			return
		}
		groupJID, err := types.ParseJID(req.JID)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, SimpleResponse{false, "bad group JID", err.Error()})
			return
		}
		var action whatsmeow.ParticipantChange
		switch req.Action {
		case "remove":
			action = whatsmeow.ParticipantChangeRemove
		case "add":
			action = whatsmeow.ParticipantChangeAdd
		case "promote":
			action = whatsmeow.ParticipantChangePromote
		case "demote":
			action = whatsmeow.ParticipantChangeDemote
		default:
			writeJSON(w, http.StatusBadRequest, SimpleResponse{false, "action must be add/remove/promote/demote", req.Action})
			return
		}
		if len(req.Targets) == 0 {
			writeJSON(w, http.StatusBadRequest, SimpleResponse{false, "targets is required", ""})
			return
		}

		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		defer cancel()
		info, err := client.GetGroupInfo(ctx, groupJID)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, SimpleResponse{false, "GetGroupInfo failed", err.Error()})
			return
		}

		digits := func(s string) string {
			return strings.Map(func(r rune) rune {
				if r >= '0' && r <= '9' {
					return r
				}
				return -1
			}, s)
		}
		// index current members by every identifier they are known under
		byNum := map[string]types.JID{}
		for _, p := range info.Participants {
			if p.PhoneNumber.User != "" {
				byNum[digits(p.PhoneNumber.User)] = p.JID
			}
			if p.JID.User != "" {
				if _, taken := byNum[digits(p.JID.User)]; !taken {
					byNum[digits(p.JID.User)] = p.JID
				}
			}
		}

		selfUser := ""
		if client.Store != nil && client.Store.ID != nil {
			selfUser = digits(client.Store.ID.User)
		}

		matched := []types.JID{}
		matchedLabels := []string{}
		unmatched := []string{}
		for _, t := range req.Targets {
			d := digits(t)
			if d == "" {
				unmatched = append(unmatched, t)
				continue
			}
			if d == selfUser {
				unmatched = append(unmatched, t+" (self, refused)")
				continue
			}
			jid, ok := byNum[d]
			if !ok {
				unmatched = append(unmatched, t)
				continue
			}
			matched = append(matched, jid)
			matchedLabels = append(matchedLabels, t+" -> "+jid.String())
		}

		if req.DryRun {
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"success": true, "dry_run": true, "action": req.Action,
				"would_change": matchedLabels, "unmatched": unmatched,
				"current_member_count": len(info.Participants),
			})
			return
		}
		if len(matched) == 0 {
			writeJSON(w, http.StatusBadRequest, map[string]interface{}{
				"success": false, "message": "no targets matched current members", "unmatched": unmatched,
			})
			return
		}

		res, err := client.UpdateGroupParticipants(ctx, groupJID, matched, action)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, SimpleResponse{false, "UpdateGroupParticipants failed", err.Error()})
			return
		}
		outcome := make([]string, 0, len(res))
		for _, p := range res {
			entry := p.JID.String()
			if p.Error != 0 {
				entry = fmt.Sprintf("%s (error %d)", entry, p.Error)
			}
			outcome = append(outcome, entry)
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"success": true, "action": req.Action,
			"changed": outcome, "unmatched": unmatched,
		})
	})
}
