package handlers

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/contactutil"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/internal/websocket"
	"github.com/valyala/fasthttp"
	"github.com/zerodha/fastglue"
)

// WebhookVerify handles Meta's webhook verification challenge
func (a *App) WebhookVerify(r *fastglue.Request) error {
	mode := string(r.RequestCtx.QueryArgs().Peek("hub.mode"))
	token := string(r.RequestCtx.QueryArgs().Peek("hub.verify_token"))
	challenge := string(r.RequestCtx.QueryArgs().Peek("hub.challenge"))

	if mode != "subscribe" {
		a.Log.Warn("Webhook verification failed - invalid mode", "mode", mode)
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "Verification failed", nil, "")
	}

	// First check against global config token
	if token == a.Config.WhatsApp.WebhookVerifyToken && token != "" {
		a.Log.Info("Webhook verified successfully (global token)")
		r.RequestCtx.SetStatusCode(fasthttp.StatusOK)
		r.RequestCtx.SetBodyString(challenge)
		return nil
	}

	// Then check against tokens stored in WhatsApp accounts
	var account models.WhatsAppAccount
	result := a.DB.Where("webhook_verify_token = ?", token).First(&account)
	if result.Error == nil {
		a.Log.Info("Webhook verified successfully (account token)", "account", account.Name)
		r.RequestCtx.SetStatusCode(fasthttp.StatusOK)
		r.RequestCtx.SetBodyString(challenge)
		return nil
	}

	a.Log.Warn("Webhook verification failed - token not found", "token", token)
	return r.SendErrorEnvelope(fasthttp.StatusForbidden, "Verification failed", nil, "")
}

// WebhookStatusError represents an error in a status update
type WebhookStatusError struct {
	Code      int    `json:"code"`
	Title     string `json:"title"`
	Message   string `json:"message"`
	ErrorData struct {
		Details string `json:"details"`
	} `json:"error_data"`
}

// TemplateStatusUpdate represents a template status update from Meta webhook
type TemplateStatusUpdate struct {
	Event                   string `json:"event"`
	MessageTemplateID       int64  `json:"message_template_id"`
	MessageTemplateName     string `json:"message_template_name"`
	MessageTemplateLanguage string `json:"message_template_language"`
	Reason                  string `json:"reason,omitempty"`
}

// WebhookStatus represents a message status update from Meta
type WebhookStatus struct {
	ID           string `json:"id"`
	Status       string `json:"status"`
	Timestamp    string `json:"timestamp"`
	RecipientID  string `json:"recipient_id"`
	Conversation *struct {
		ID string `json:"id"`
	} `json:"conversation,omitempty"`
	Pricing *struct {
		Billable     bool   `json:"billable"`
		PricingModel string `json:"pricing_model"`
		Category     string `json:"category"`
	} `json:"pricing,omitempty"`
	Errors []WebhookStatusError `json:"errors,omitempty"`
}

// WebhookPayload represents the incoming webhook from Meta
type WebhookPayload struct {
	Object string `json:"object"`
	Entry  []struct {
		ID      string `json:"id"`
		Time    int64  `json:"time"` // Unix seconds, when Meta sent the webhook
		Changes []struct {
			Value struct {
				MessagingProduct string `json:"messaging_product"`
				Metadata         struct {
					DisplayPhoneNumber string `json:"display_phone_number"`
					PhoneNumberID      string `json:"phone_number_id"`
				} `json:"metadata"`
				// Template status update fields (when field == "message_template_status_update")
				Event                   string `json:"event,omitempty"`
				MessageTemplateID       int64  `json:"message_template_id,omitempty"`
				MessageTemplateName     string `json:"message_template_name,omitempty"`
				MessageTemplateLanguage string `json:"message_template_language,omitempty"`
				Reason                  string `json:"reason,omitempty"`
				Contacts                []struct {
					Profile struct {
						Name     string `json:"name"`
						Username string `json:"username,omitempty"`
					} `json:"profile"`
					WaID   string `json:"wa_id"`
					UserID string `json:"user_id,omitempty"` // BSUID
				} `json:"contacts"`
				Messages        []IncomingTextMessage `json:"messages,omitempty"`
				Statuses        []WebhookStatus       `json:"statuses,omitempty"`
				UserPreferences []struct {
					WaID      string `json:"wa_id"`
					UserID    string `json:"user_id,omitempty"`
					Category  string `json:"category"`
					Value     string `json:"value"`
					Timestamp int64  `json:"timestamp"`
				} `json:"user_preferences,omitempty"`
				Calls []struct {
					ID         string `json:"id"`
					From       string `json:"from"`
					FromUserID string `json:"from_user_id,omitempty"` // BSUID
					To         string `json:"to"`
					ToUserID   string `json:"to_user_id,omitempty"` // BSUID
					Timestamp  string `json:"timestamp"`
					Type       string `json:"type"`
					Event      string `json:"event"`
					Direction  string `json:"direction,omitempty"`
					Session    *struct {
						SDPType string `json:"sdp_type"`
						SDP     string `json:"sdp"`
					} `json:"session,omitempty"`
					Error *struct {
						Code    int    `json:"code"`
						Message string `json:"message"`
					} `json:"error,omitempty"`
					// Terminate webhook fields
					Status    json.RawMessage `json:"status,omitempty"`
					StartTime string          `json:"start_time,omitempty"`
					EndTime   string          `json:"end_time,omitempty"`
					Duration  int             `json:"duration,omitempty"`
				} `json:"calls,omitempty"`
				// Contact state sync fields (when field == "smb_app_state_sync")
				Action             string `json:"action,omitempty"`
				ContactName        string `json:"contact_name,omitempty"`
				ContactFirstName   string `json:"contact_first_name,omitempty"`
				ContactPhoneNumber string `json:"contact_phone_number,omitempty"`
				// Message echoes fields (when field == "smb_message_echoes")
				MessageEchoes []IncomingTextMessage `json:"message_echoes,omitempty"`
			} `json:"value"`
			Field string `json:"field"`
		} `json:"changes"`
	} `json:"entry"`
}

// WebhookHandler processes incoming webhook events from Meta
func (a *App) WebhookHandler(r *fastglue.Request) error {
	body := r.RequestCtx.PostBody()
	signature := r.RequestCtx.Request.Header.Peek("X-Hub-Signature-256")

	var payload WebhookPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		a.Log.Error("Failed to parse webhook payload", "error", err)
		return r.SendErrorEnvelope(fasthttp.StatusBadRequest, "Invalid payload", nil, "")
	}

	// Verify the signature before processing any field.
	auth, refuse := a.authorizeWebhook(body, signature, &payload)
	if refuse == fasthttp.StatusForbidden {
		return r.SendErrorEnvelope(fasthttp.StatusForbidden, "Invalid signature", nil, "")
	}
	if refuse != 0 {
		return r.SendErrorEnvelope(refuse, "Failed to verify webhook", nil, "")
	}

	// Process each entry
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			// Handle template status updates
			if change.Field == "message_template_status_update" {
				a.Log.Info("Received template status update",
					"event", change.Value.Event,
					"template_name", change.Value.MessageTemplateName,
					"template_language", change.Value.MessageTemplateLanguage,
					"waba_id", entry.ID,
				)
				go a.applyTemplateStatusUpdate(auth.byWABA[entry.ID], change.Value.Event, change.Value.MessageTemplateName, change.Value.MessageTemplateLanguage, change.Value.Reason, entry.Time)
				continue
			}

			// Every other change belongs to one phone number. Skip it when
			// the number is not a known account: its handlers look records
			// up by message or call ID alone, so an unknown number would let
			// an unsigned request change another tenant's data.
			// accounts are the ones the signature proves for this number,
			// oldest first. Events that create records (incoming messages,
			// calls, contacts) go to the first; events about an existing
			// message or call are matched against all of them.
			accounts := auth.byPhone[change.Value.Metadata.PhoneNumberID]
			if len(accounts) == 0 {
				// Fields without a phone number ID (account_update and the
				// like) were never handled; only warn for an unknown number.
				if change.Value.Metadata.PhoneNumberID != "" {
					a.Log.Warn("Skipping webhook change for an unknown phone number",
						"field", change.Field,
						"phone_number_id", change.Value.Metadata.PhoneNumberID,
					)
				}
				continue
			}
			account := accounts[0]

			// Handle user preferences (marketing opt-out/in)
			if change.Field == "user_preferences" {
				for _, pref := range change.Value.UserPreferences {
					if pref.Category == "marketing_messages" {
						go a.processMarketingPreference(account, pref.WaID, pref.UserID, pref.Value)
					}
				}
				continue
			}

			// Handle voice call events (processed sequentially to preserve event order
			// and avoid race conditions between ringing/connect for the same call)
			if change.Field == "calls" {
				phoneNumberID := change.Value.Metadata.PhoneNumberID
				for _, call := range change.Value.Calls {
					a.Log.Info("Received call event",
						"call_id", call.ID,
						"from", call.From,
						"event", call.Event,
						"direction", call.Direction,
						"has_sdp", call.Session != nil && call.Session.SDP != "",
						"phone_number_id", phoneNumberID,
					)
					a.processCallWebhook(accounts, call)
				}

				// Business-initiated call status webhooks (RINGING/ACCEPTED/REJECTED)
				// arrive in the statuses array under field="calls"
				for _, status := range change.Value.Statuses {
					if status.Status == "" {
						continue
					}
					a.Log.Info("Received call status event",
						"call_id", status.ID,
						"status", status.Status,
					)
					a.processCallStatusWebhook(accounts, status)
				}
				continue
			}

			// Handle contact state sync (coexistence)
			if change.Field == "smb_app_state_sync" {
				phoneNumberID := change.Value.Metadata.PhoneNumberID
				a.Log.Info("Received smb_app_state_sync event",
					"phone_number_id", phoneNumberID,
					"action", change.Value.Action,
					"contact_phone_number", change.Value.ContactPhoneNumber,
					"contact_name", change.Value.ContactName,
				)
				go a.processContactSync(account, change.Value.ContactPhoneNumber, change.Value.ContactName, change.Value.Action)
				continue
			}

			// Handle message echoes (coexistence)
			if change.Field == "smb_message_echoes" {
				phoneNumberID := change.Value.Metadata.PhoneNumberID
				for _, echo := range change.Value.MessageEchoes {
					a.Log.Info("Received message echo",
						"from", echo.From,
						"type", echo.Type,
						"phone_number_id", phoneNumberID,
					)
					go a.processMessageEcho(account, echo)
				}
				continue
			}

			if change.Field != "messages" {
				continue
			}

			phoneNumberID := change.Value.Metadata.PhoneNumberID

			// Process messages
			for _, msg := range change.Value.Messages {
				a.Log.Info("Received message",
					"from", msg.From,
					"type", msg.Type,
					"phone_number_id", phoneNumberID,
				)

				// Handle call permission replies before regular message processing
				if msg.Type == "interactive" && msg.Interactive != nil &&
					msg.Interactive.Type == "call_permission_reply" &&
					msg.Interactive.CallPermissionReply != nil {
					cpr := msg.Interactive.CallPermissionReply
					expTS, err := cpr.ExpirationTimestamp.Int64()
					if err != nil {
						a.Log.Error("Failed to parse call permission expiration timestamp", "error", err, "from", msg.From)
						continue
					}
					go a.processCallPermissionReply(account, msg.From, &CallPermissionReplyData{
						Response:            cpr.Response,
						IsPermanent:         cpr.IsPermanent,
						ExpirationTimestamp: expTS,
						ResponseSource:      cpr.ResponseSource,
					})
					continue
				}

				// Get contact profile name (match by phone or BSUID)
				profileName := ""
				for _, contact := range change.Value.Contacts {
					if (msg.From != "" && contact.WaID == msg.From) || (msg.FromUserID != "" && contact.UserID == msg.FromUserID) {
						profileName = contact.Profile.Name
						break
					}
				}

				// If phone number is missing (username user), skip — BSUID-only messaging not yet supported
				if msg.From == "" {
					a.Log.Warn("Incoming message without phone number (username user), skipping",
						"bsuid", msg.FromUserID, "message_id", msg.ID)
					continue
				}

				// Process message asynchronously
				go a.processIncomingMessage(account, msg, profileName)
			}

			// Process status updates
			for _, status := range change.Value.Statuses {
				a.Log.Info("Received status update",
					"message_id", status.ID,
					"status", status.Status,
				)

				go a.processStatusUpdate(accounts, status)
			}
		}
	}

	// Always respond with 200 to acknowledge receipt
	return r.SendEnvelope(map[string]string{"status": "ok"})
}

func (a *App) processIncomingMessage(account *models.WhatsAppAccount, msg IncomingTextMessage, profileName string) {
	phoneNumberID := account.PhoneID
	defer func() {
		if r := recover(); r != nil {
			a.Log.Error("Panic recovered in processIncomingMessage", "panic", r, "phone_id", phoneNumberID, "message_id", msg.ID)
		}
	}()

	// Check for duplicate message - Meta sometimes sends the same message multiple times
	if msg.ID != "" {
		var existingMsg models.Message
		if err := a.DB.Where("whats_app_message_id = ? AND organization_id = ?", msg.ID, account.OrganizationID).First(&existingMsg).Error; err == nil {
			a.Log.Debug("Duplicate message detected, skipping", "message_id", msg.ID)
			return
		}
	}

	// Process the message with chatbot logic
	a.processIncomingMessageFull(account, msg, profileName)
}

// processStatusUpdate applies a message status to the message of one of the
// given accounts' organizations. accounts are the ones the webhook's
// signature proves for the phone number; it must not be empty.
func (a *App) processStatusUpdate(accounts []*models.WhatsAppAccount, status WebhookStatus) {
	defer func() {
		if r := recover(); r != nil {
			a.Log.Error("Panic recovered in processStatusUpdate", "panic", r, "status_id", status.ID)
		}
	}()
	if len(accounts) == 0 {
		return
	}

	messageID := status.ID
	statusValue := status.Status

	a.Log.Info("Processing status update", "message_id", messageID, "status", statusValue, "account", accounts[0].Name)

	// Update messages table - this also handles campaign stats via incrementCampaignStat
	a.updateAccountMessageStatus(accountOrgIDs(accounts), messageID, statusValue, status.Errors)
}

// accountOrgIDs returns the organization IDs of the accounts.
func accountOrgIDs(accounts []*models.WhatsAppAccount) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(accounts))
	for _, account := range accounts {
		ids = append(ids, account.OrganizationID)
	}
	return ids
}

// statusPriority returns the priority of a status (higher = more progressed)
func statusPriority(status models.MessageStatus) int {
	switch status {
	case models.MessageStatusPending:
		return 0
	case models.MessageStatusSent:
		return 1
	case models.MessageStatusDelivered:
		return 2
	case models.MessageStatusRead:
		return 3
	case models.MessageStatusFailed:
		return 4 // Failed can override any status
	default:
		return -1
	}
}

// updateMessageStatus updates the status of a regular message in the messages table
func (a *App) updateMessageStatus(whatsappMsgID, statusValue string, errors []WebhookStatusError) {
	a.updateAccountMessageStatus(nil, whatsappMsgID, statusValue, errors)
}

// updateAccountMessageStatus is updateMessageStatus limited to the messages
// of the given organizations, as a webhook may only change its own tenant's
// messages. (Not by account name: renaming an account does not rename its
// existing messages.) A nil orgIDs matches any message.
func (a *App) updateAccountMessageStatus(orgIDs []uuid.UUID, whatsappMsgID, statusValue string, errors []WebhookStatusError) {
	// Messages that were never sent (a failed send, a pending campaign
	// recipient) have an empty WhatsApp message ID. A status without an ID
	// must not match them.
	if whatsappMsgID == "" {
		a.Log.Warn("Ignoring status update without a message ID", "status", statusValue)
		return
	}

	// Find the message by WhatsApp message ID
	var message models.Message
	query := a.DB.Where("whats_app_message_id = ?", whatsappMsgID)
	if orgIDs != nil {
		query = query.Where("organization_id IN ?", orgIDs)
	}
	result := query.First(&message)
	if result.Error != nil {
		a.Log.Debug("No message found for status update", "whats_app_message_id", whatsappMsgID)
		return
	}

	newStatus := models.MessageStatus(statusValue)
	currentPriority := statusPriority(message.Status)
	newPriority := statusPriority(newStatus)

	// Only update if new status is a progression (higher priority) or if it's failed
	if newPriority <= currentPriority && newStatus != models.MessageStatusFailed {
		a.Log.Debug("Ignoring status update - not a progression",
			"message_id", message.ID,
			"current_status", message.Status,
			"new_status", statusValue)
		return
	}

	updates := map[string]any{}

	switch newStatus {
	case models.MessageStatusSent:
		updates["status"] = models.MessageStatusSent
	case models.MessageStatusDelivered:
		updates["status"] = models.MessageStatusDelivered
	case models.MessageStatusRead:
		updates["status"] = models.MessageStatusRead
	case models.MessageStatusFailed:
		updates["status"] = models.MessageStatusFailed
		if len(errors) > 0 {
			// Prefer error_data.details (most descriptive), then Message, then Title.
			errText := errors[0].ErrorData.Details
			if errText == "" {
				errText = errors[0].Message
			}
			if errText == "" || errText == errors[0].Title {
				errText = errors[0].Title
			}

			updates["error_message"] = errText
		}
	default:
		a.Log.Debug("Ignoring message status update", "status", statusValue)
		return
	}

	if err := a.DB.Model(&message).Updates(updates).Error; err != nil {
		a.Log.Error("Failed to update message status", "error", err, "message_id", message.ID)
		return
	}

	a.Log.Info("Updated message status", "message_id", message.ID, "status", statusValue)

	// Update campaign stats and recipient status if this is a campaign message
	if message.Metadata != nil {
		if campaignID, ok := message.Metadata["campaign_id"].(string); ok && campaignID != "" {
			a.incrementCampaignStat(campaignID, statusValue)

			// Update the BulkMessageRecipient status and timestamps
			recipientUpdates := map[string]any{
				"status": newStatus,
			}
			switch newStatus {
			case models.MessageStatusDelivered:
				recipientUpdates["delivered_at"] = time.Now()
			case models.MessageStatusRead:
				recipientUpdates["read_at"] = time.Now()
			case models.MessageStatusFailed:
				if errMsg, ok := updates["error_message"].(string); ok && errMsg != "" {
					recipientUpdates["error_message"] = errMsg
				}
			}
			a.DB.Model(&models.BulkMessageRecipient{}).
				Where("whats_app_message_id = ? AND campaign_id = ?", whatsappMsgID, campaignID).
				Updates(recipientUpdates)
		}
	}

	// Broadcast status update via WebSocket
	if a.WSHub != nil {
		wsPayload := map[string]any{
			"message_id": message.ID.String(),
			"status":     statusValue,
		}
		if errMsg, ok := updates["error_message"].(string); ok && errMsg != "" {
			wsPayload["error_message"] = errMsg
		}
		a.WSHub.BroadcastToOrg(message.OrganizationID, websocket.WSMessage{
			Type:    websocket.TypeStatusUpdate,
			Payload: wsPayload,
		})
	}
}

// templateStatusForEvent returns the template status that a
// message_template_status_update event leaves, and false when the event
// doesn't change the status.
//
// Most events are the new status itself. REINSTATED means the template can
// be sent again, so it is APPROVED. FLAGGED (negative feedback, still
// sendable) and LOCKED (can't be edited) are not statuses: Meta's templates
// API never returns them. UNARCHIVED restores the template's previous
// status, which the webhook doesn't carry, so it takes a sync.
func templateStatusForEvent(event string) (string, bool) {
	switch event {
	case "REINSTATED":
		return string(models.TemplateStatusApproved), true
	case "APPROVED", "REJECTED", "PENDING", "PAUSED", "DISABLED", "IN_APPEAL",
		"ARCHIVED", "DELETED", "PENDING_DELETION", "LIMIT_EXCEEDED":
		return event, true
	default:
		return "", false
	}
}

// processTemplateStatusUpdate updates template status when Meta sends a
// status update webhook. eventTime is the webhook's entry.time in Unix
// seconds, or 0 if it is missing.
func (a *App) processTemplateStatusUpdate(wabaID, event, templateName, templateLanguage, reason string, eventTime int64) {
	// Find WhatsApp accounts that use this WABA ID (business_id field)
	var accounts []models.WhatsAppAccount
	if err := a.DB.Where("business_id = ?", wabaID).Find(&accounts).Error; err != nil {
		a.Log.Error("Failed to find WhatsApp accounts for WABA", "error", err, "waba_id", wabaID)
		return
	}

	if len(accounts) == 0 {
		a.Log.Warn("No WhatsApp accounts found for WABA", "waba_id", wabaID)
		return
	}

	a.applyTemplateStatusUpdate(accounts, event, templateName, templateLanguage, reason, eventTime)
}

// applyTemplateStatusUpdate applies a template status webhook to the given
// accounts. The webhook handler passes only the accounts whose App Secret
// the request's signature matches (or that have no App Secret).
func (a *App) applyTemplateStatusUpdate(accounts []models.WhatsAppAccount, event, templateName, templateLanguage, reason string, eventTime int64) {
	if templateName == "" {
		a.Log.Warn("Template status update missing template name")
		return
	}

	event = strings.ToUpper(event)
	status, ok := templateStatusForEvent(event)
	if !ok {
		a.Log.Info("Template status event does not change the status",
			"event", event,
			"template", templateName,
			"language", templateLanguage,
			"reason", reason,
		)
		return
	}

	updates := map[string]any{"status": status}
	var eventAt time.Time
	if eventTime > 0 {
		eventAt = time.Unix(eventTime, 0)
		updates["status_event_at"] = eventAt
	}

	// Update template for each account that has it
	for _, account := range accounts {
		// Each webhook is handled in its own goroutine and Meta retries
		// deliveries, so they can arrive out of order. Skip a webhook older
		// than the one already applied.
		query := a.DB.Model(&models.Template{}).
			Where("organization_id = ? AND whats_app_account = ? AND name = ? AND language = ?", account.OrganizationID, account.Name, templateName, templateLanguage)
		if eventTime > 0 {
			query = query.Where("status_event_at IS NULL OR status_event_at <= ?", eventAt)
		}
		result := query.Updates(updates)

		if result.Error != nil {
			a.Log.Error("Failed to update template status",
				"error", result.Error,
				"account", account.Name,
				"template", templateName,
				"language", templateLanguage,
			)
			continue
		}

		if result.RowsAffected > 0 {
			a.Log.Info("Updated template status from webhook",
				"account", account.Name,
				"template", templateName,
				"language", templateLanguage,
				"status", status,
				"reason", reason,
			)
		}
	}
}

// webhookAuth is what a verified webhook request may act on.
type webhookAuth struct {
	// byPhone maps each phone number ID the payload names to the accounts
	// the signature proves for it, oldest first (see webhookAccountsForPhone).
	// A per-number change whose phone number ID is not here is not processed.
	byPhone map[string][]*models.WhatsAppAccount
	// byWABA maps each WABA ID (entry.id) of a template status update to the
	// accounts the update may change.
	byWABA map[string][]models.WhatsAppAccount
}

// signedBy reports whether the request may act for account. An account with
// an App Secret must match the X-Hub-Signature-256 header: Meta signs every
// request once the secret is set, so a missing or wrong signature means the
// request did not come from that account's Meta app. An account without an
// App Secret cannot be verified and is accepted, as before.
func signedBy(account *models.WhatsAppAccount, body, signature []byte) bool {
	if account.AppSecret == "" {
		return true
	}
	return len(signature) > 0 && verifyWebhookSignature(body, signature, []byte(account.AppSecret))
}

// authorizeWebhook checks the signature against every account the payload
// names and returns what the request may act on. It returns a non-zero HTTP
// status when the request must be refused.
//
//   - A per-number change (messages, statuses, calls, preferences,
//     coexistence events) is processed only for a known phone number ID,
//     and only for the accounts webhookAccountsForPhone returns. Every phone
//     number ID in the payload is checked, not only the first, so a request
//     signed with one tenant's secret cannot carry events for another
//     tenant's number.
//   - A template status update (no phone number ID) is routed by WABA ID,
//     which several accounts may share. It is applied only to the accounts
//     the signature proves, plus accounts without an App Secret.
//
// Meta batches the events of every number of an app into one request, so a
// number or WABA the signature does not prove is left out and only its
// changes are skipped. The request is refused only when that leaves nothing
// to act on: one account with a wrong App Secret must not block the events
// of the others in the same request.
func (a *App) authorizeWebhook(body, signature []byte, payload *WebhookPayload) (*webhookAuth, int) {
	auth := &webhookAuth{
		byPhone: make(map[string][]*models.WhatsAppAccount),
		byWABA:  make(map[string][]models.WhatsAppAccount),
	}
	refused := false
	seenPhone := make(map[string]bool)
	seenWABA := make(map[string]bool)
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			if change.Field == "message_template_status_update" {
				if entry.ID == "" || seenWABA[entry.ID] {
					continue
				}
				seenWABA[entry.ID] = true
				var accounts []models.WhatsAppAccount
				if err := a.DB.Where("business_id = ?", entry.ID).Find(&accounts).Error; err != nil {
					a.Log.Error("Failed to look up accounts for webhook signature check", "error", err, "waba_id", entry.ID)
					return nil, fasthttp.StatusInternalServerError
				}
				allowed := make([]models.WhatsAppAccount, 0, len(accounts))
				for i := range accounts {
					a.decryptAccountSecrets(&accounts[i])
					if signedBy(&accounts[i], body, signature) {
						allowed = append(allowed, accounts[i])
					} else {
						a.Log.Warn("Webhook signature does not match account, skipping it", "account", accounts[i].Name, "waba_id", entry.ID)
					}
				}
				// Refuse only when no account may take the update. An
				// account without an App Secret still takes it when another
				// account of the WABA has a secret that does not match, so
				// a tenant entering this WABA ID with a wrong secret cannot
				// block the update.
				if len(accounts) > 0 && len(allowed) == 0 {
					a.Log.Warn("Template status webhook signature matches no account", "waba_id", entry.ID)
					refused = true
					continue
				}
				if len(allowed) > 0 {
					auth.byWABA[entry.ID] = allowed
				}
				continue
			}

			phoneNumberID := change.Value.Metadata.PhoneNumberID
			if phoneNumberID == "" || seenPhone[phoneNumberID] {
				continue
			}
			seenPhone[phoneNumberID] = true
			accounts, refuse := a.webhookAccountsForPhone(phoneNumberID, body, signature)
			switch {
			case refuse == fasthttp.StatusForbidden:
				refused = true
			case refuse != 0:
				return nil, refuse
			case len(accounts) > 0:
				auth.byPhone[phoneNumberID] = accounts
			}
		}
	}
	if refused && len(auth.byPhone) == 0 && len(auth.byWABA) == 0 {
		return nil, fasthttp.StatusForbidden
	}
	return auth, 0
}

// webhookAccountsForPhone returns the accounts a per-number change is for,
// oldest first, or none for an unknown phone number ID. Accounts of
// different organizations may have the same phone number ID: new ones are
// refused (see phoneIDUsedByAnotherOrg), but older data can hold them. The
// accounts the signature proves are returned; only when it proves none are
// the accounts without an App Secret returned, so an unverified account
// never takes another account's signed webhooks. When every account with
// the ID has an App Secret and none matches, 403 is returned.
//
// The accounts are always read from the database in creation order, not
// from the per-phone cache, so that the first is the oldest. Events that
// create records go to the first account only; the first to connect a
// number is taken to be its owner.
func (a *App) webhookAccountsForPhone(phoneNumberID string, body, signature []byte) ([]*models.WhatsAppAccount, int) {
	var accounts []models.WhatsAppAccount
	if err := a.DB.Where("phone_id = ?", phoneNumberID).Order("created_at ASC, id ASC").Find(&accounts).Error; err != nil {
		a.Log.Error("Failed to look up accounts for webhook signature check", "error", err, "phone_id", phoneNumberID)
		return nil, fasthttp.StatusInternalServerError
	}
	if len(accounts) == 0 {
		return nil, 0 // unknown number: its changes are skipped
	}
	var proven, unverified []*models.WhatsAppAccount
	for i := range accounts {
		a.decryptAccountSecrets(&accounts[i])
		switch {
		case accounts[i].AppSecret == "":
			unverified = append(unverified, &accounts[i])
		case signedBy(&accounts[i], body, signature):
			proven = append(proven, &accounts[i])
		}
	}
	if len(proven) > 0 {
		return proven, 0
	}
	if len(unverified) > 0 {
		return unverified, 0
	}
	a.Log.Warn("Webhook signature does not match account", "phone_id", phoneNumberID, "signed", len(signature) > 0)
	return nil, fasthttp.StatusForbidden
}

// phoneIDUsedByAnotherOrg reports whether an account of another organization
// already has the phone number ID. Webhooks are routed by phone number ID,
// so a second organization claiming the same ID could receive the first
// one's messages; account create and update refuse it.
func (a *App) phoneIDUsedByAnotherOrg(phoneID string, orgID uuid.UUID) (bool, error) {
	var count int64
	err := a.DB.Model(&models.WhatsAppAccount{}).
		Where("phone_id = ? AND organization_id <> ?", phoneID, orgID).
		Count(&count).Error
	return count > 0, err
}

// verifyWebhookSignature verifies the X-Hub-Signature-256 header from Meta.
// The signature is HMAC-SHA256 of the request body using the App Secret.
func verifyWebhookSignature(body, signature, appSecret []byte) bool {
	// Signature format: "sha256=<hex_signature>"
	prefix := []byte("sha256=")
	if !bytes.HasPrefix(signature, prefix) {
		return false
	}

	expectedSig := bytes.TrimPrefix(signature, prefix)

	// Compute HMAC-SHA256
	mac := hmac.New(sha256.New, appSecret)
	mac.Write(body)
	computedSig := make([]byte, hex.EncodedLen(mac.Size()))
	hex.Encode(computedSig, mac.Sum(nil))

	// Constant-time comparison to prevent timing attacks
	return hmac.Equal(expectedSig, computedSig)
}

// processMarketingPreference updates a contact's marketing opt-out status
// based on the user_preferences webhook from Meta.
func (a *App) processMarketingPreference(account *models.WhatsAppAccount, userPhone, bsuid, value string) {

	// Find contact by phone number, or by BSUID if phone is empty
	var contact models.Contact
	if userPhone != "" {
		if err := a.DB.Where("phone_number = ? AND organization_id = ?", userPhone, account.OrganizationID).First(&contact).Error; err != nil {
			a.Log.Info("Contact not found for marketing preference", "phone", userPhone)
			return
		}
	} else if bsuid != "" {
		if err := a.DB.Where("bs_uid = ? AND organization_id = ?", bsuid, account.OrganizationID).First(&contact).Error; err != nil {
			a.Log.Info("Contact not found by BSUID for marketing preference", "bsuid", bsuid)
			return
		}
	} else {
		a.Log.Warn("Marketing preference webhook with no phone or BSUID, skipping")
		return
	}

	optOut := value == "stop"
	if err := a.DB.Model(&contact).Update("marketing_opt_out", optOut).Error; err != nil {
		a.Log.Error("Failed to update marketing opt-out", "error", err, "contact_id", contact.ID, "opt_out", optOut)
		return
	}

	a.Log.Info("Marketing preference updated",
		"contact_id", contact.ID,
		"phone", userPhone,
		"bsuid", bsuid,
		"opt_out", optOut,
	)
}

// processMessageEcho handles mirroring of messages sent from the mobile WhatsApp Business App.
func (a *App) processMessageEcho(account *models.WhatsAppAccount, msg IncomingTextMessage) {
	phoneNumberID := account.PhoneID
	defer func() {
		if r := recover(); r != nil {
			a.Log.Error("Panic recovered in processMessageEcho", "panic", r, "phone_id", phoneNumberID, "message_id", msg.ID)
		}
	}()

	// Check for duplicate message - Meta sometimes sends the same message multiple times
	if msg.ID != "" {
		var existingMsg models.Message
		if err := a.DB.Where("whats_app_message_id = ? AND organization_id = ?", msg.ID, account.OrganizationID).First(&existingMsg).Error; err == nil {
			a.Log.Debug("Duplicate echo message detected, skipping", "message_id", msg.ID)
			return
		}
	}

	// Get or create contact (always do this for all echoed messages)
	// For message echoes, the message is sent TO the contact FROM the business.
	contactPhone := msg.To
	if contactPhone == "" {
		a.Log.Warn("Message echo missing 'to' field, falling back to 'from'", "from", msg.From)
		contactPhone = msg.From
	}

	contact, _, err := contactutil.GetOrCreateContact(a.DB, account.OrganizationID, contactPhone, "")
	if err != nil {
		a.Log.Error("Failed to get or create contact for echo", "phone", contactPhone, "error", err)
		return
	}

	a.storeContactBSUID(contact, msg.FromUserID)

	// Get message content - handle text and media
	extracted := a.extractMessageContent(context.Background(), msg, account)
	messageText := extracted.Text
	messageType := extracted.Type
	mediaInfo := extracted.Media

	// Save message as outgoing, status sent
	now := time.Now()
	message := models.Message{
		BaseModel:         models.BaseModel{ID: uuid.New()},
		OrganizationID:    account.OrganizationID,
		WhatsAppAccount:   account.Name,
		ContactID:         contact.ID,
		WhatsAppMessageID: msg.ID,
		Direction:         models.DirectionOutgoing,
		MessageType:       models.MessageType(messageType),
		Content:           messageText,
		Status:            models.MessageStatusSent,
	}

	// Reply context
	if msg.Context != nil && msg.Context.ID != "" {
		var replyToMsg models.Message
		if err := a.DB.Where("whats_app_message_id = ? AND organization_id = ?", msg.Context.ID, account.OrganizationID).First(&replyToMsg).Error; err == nil {
			message.IsReply = true
			message.ReplyToMessageID = &replyToMsg.ID
		}
	}

	// Add media fields if present
	if mediaInfo != nil {
		message.MediaURL = mediaInfo.MediaURL
		message.MediaMimeType = mediaInfo.MediaMimeType
		message.MediaFilename = mediaInfo.MediaFilename
	}

	if err := a.DB.Create(&message).Error; err != nil {
		a.Log.Error("Failed to save echoed message", "error", err)
		return
	}

	// Update contact's last message info
	preview := messageText
	if len(preview) > 100 {
		preview = preview[:97] + "..."
	}
	if messageType != "text" && messageType != "button_reply" && messageType != "nfm_reply" {
		preview = "[" + messageType + "]"
	}

	a.DB.Model(contact).Updates(map[string]any{
		"last_message_at":      now,
		"last_message_preview": preview,
		"is_read":              true, // Echoes from mobile app are outgoing, so conversation is read
		"whats_app_account":    account.Name,
	})

	// Broadcast new message via WebSocket to keep UI updated
	a.broadcastNewMessage(account.OrganizationID, &message, contact)

	// Dispatch webhook for outgoing message
	a.DispatchWebhook(account.OrganizationID, models.WebhookEventMessageOutgoing, MessageEventData{
		MessageID:       message.ID.String(),
		ContactID:       contact.ID.String(),
		ContactPhone:    contact.PhoneNumber,
		ContactName:     contact.ProfileName,
		MessageType:     models.MessageType(messageType),
		Content:         messageText,
		MediaURL:        messageMediaURL(&message),
		MediaMimeType:   message.MediaMimeType,
		MediaFilename:   message.MediaFilename,
		WhatsAppAccount: account.Name,
		Direction:       models.DirectionOutgoing,
	})
}

// processContactSync handles contact additions and deletions from the mobile app address book.
func (a *App) processContactSync(account *models.WhatsAppAccount, contactPhone, contactName, action string) {
	phoneNumberID := account.PhoneID
	defer func() {
		if r := recover(); r != nil {
			a.Log.Error("Panic recovered in processContactSync", "panic", r, "phone_id", phoneNumberID, "phone", contactPhone)
		}
	}()

	switch action {
	case "add":
		contact, isNewContact, err := contactutil.GetOrCreateContact(a.DB, account.OrganizationID, contactPhone, contactName)
		if err != nil {
			a.Log.Error("Failed to sync new contact from app state sync", "phone", contactPhone, "error", err)
			return
		}

		a.Log.Info("Synced contact (add) from mobile app", "contact_id", contact.ID, "is_new", isNewContact)

		if isNewContact {
			a.DispatchWebhook(account.OrganizationID, models.WebhookEventContactCreated, ContactEventData{
				ContactID:       contact.ID.String(),
				ContactPhone:    contact.PhoneNumber,
				ContactName:     contact.ProfileName,
				WhatsAppAccount: account.Name,
			})
		}
	case "remove":
		// Try to find the contact first using the FindContact helper
		contact, err := contactutil.FindContact(a.DB, account.OrganizationID, contactPhone)
		if err == nil {
			if err := a.DB.Delete(contact).Error; err != nil {
				a.Log.Error("Failed to delete contact on sync remove", "contact_id", contact.ID, "error", err)
			} else {
				a.Log.Info("Soft-deleted synced contact (remove) from mobile app", "contact_id", contact.ID, "phone", contactPhone)
			}
		} else {
			a.Log.Info("Contact not found for sync remove", "phone", contactPhone)
		}
	default:
		a.Log.Warn("Unknown contact sync action", "action", action)
	}
}
