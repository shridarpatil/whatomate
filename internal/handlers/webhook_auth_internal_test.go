package handlers

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/calling"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
)

func signBody(body []byte, secret string) []byte {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return []byte("sha256=" + hex.EncodeToString(mac.Sum(nil)))
}

// authTestAccount stores an account in a new organization.
func authTestAccount(t *testing.T, app *App, appSecret, businessID string) *models.WhatsAppAccount {
	t.Helper()
	uid := uuid.New().String()[:8]
	org := models.Organization{BaseModel: models.BaseModel{ID: uuid.New()}, Name: "auth-" + uid, Slug: "auth-" + uid}
	require.NoError(t, app.DB.Create(&org).Error)
	if businessID == "" {
		businessID = "waba-" + uid
	}
	acc := &models.WhatsAppAccount{
		BaseModel:      models.BaseModel{ID: uuid.New()},
		OrganizationID: org.ID,
		Name:           "auth-acct-" + uid,
		PhoneID:        "auth-phone-" + uid,
		BusinessID:     businessID,
		AccessToken:    "token",
		AppSecret:      appSecret,
	}
	require.NoError(t, app.DB.Create(acc).Error)
	return acc
}

func authPayload(t *testing.T, raw string) (*WebhookPayload, []byte) {
	t.Helper()
	var p WebhookPayload
	require.NoError(t, json.Unmarshal([]byte(raw), &p))
	return &p, []byte(raw)
}

// A change for a phone number no account has is not authorized, so it is
// never processed: its handlers look records up by message or call ID only.
func TestAuthorizeWebhook_UnknownPhoneNotAuthorized(t *testing.T) {
	app := webhookTestApp(t)
	payload, body := authPayload(t, `{"object":"whatsapp_business_account","entry":[{"id":"x","changes":[
		{"field":"messages","value":{"metadata":{"phone_number_id":"no-such-phone"},"statuses":[{"id":"wamid.X","status":"failed"}]}}]}]}`)

	auth, refuse := app.authorizeWebhook(body, nil, payload)
	require.Zero(t, refuse)
	assert.Empty(t, auth.byPhone)
}

// A status update may only change a message of the account's organization:
// an account without an App Secret (so unverifiable) must not reach another
// tenant's messages by their WhatsApp message ID. An account of the same
// organization still matches after a rename, since renaming an account does
// not rename its existing messages.
func TestProcessStatusUpdate_OnlyOwnAccountsMessages(t *testing.T) {
	app := webhookTestApp(t)
	_, msg, _, _ := webhookTestData(t, app, models.MessageStatusSent)
	victim := models.WhatsAppAccount{OrganizationID: msg.OrganizationID, Name: "renamed-" + msg.WhatsAppAccount}
	other := authTestAccount(t, app, "", "")

	app.processStatusUpdate(other, WebhookStatus{ID: msg.WhatsAppMessageID, Status: "failed"})
	var got models.Message
	require.NoError(t, app.DB.First(&got, msg.ID).Error)
	assert.Equal(t, models.MessageStatusSent, got.Status, "another account's status must not apply")

	app.processStatusUpdate(&victim, WebhookStatus{ID: msg.WhatsAppMessageID, Status: "delivered"})
	require.NoError(t, app.DB.First(&got, msg.ID).Error)
	assert.Equal(t, models.MessageStatusDelivered, got.Status, "own account's status applies")
}

// A reaction may only change a message of the account's organization, both
// by exact WhatsApp message ID and by the WAMID suffix fallback.
func TestHandleIncomingReaction_OnlyOwnOrganizationsMessages(t *testing.T) {
	app := webhookTestApp(t)
	_, msg, _, _ := webhookTestData(t, app, models.MessageStatusSent)
	suffix := "UNIQ" + uuid.New().String()[:8]
	msg.WhatsAppMessageID = "wamid.AAFQIAERgS" + suffix
	require.NoError(t, app.DB.Model(&models.Message{}).Where("id = ?", msg.ID).Update("whats_app_message_id", msg.WhatsAppMessageID).Error)
	victim := &models.WhatsAppAccount{OrganizationID: msg.OrganizationID, Name: msg.WhatsAppAccount}
	other := authTestAccount(t, app, "", "")

	hasReaction := func() bool {
		var got models.Message
		require.NoError(t, app.DB.First(&got, msg.ID).Error)
		_, ok := got.Metadata["reactions"]
		return ok
	}

	app.handleIncomingReaction(other, "15550001111", msg.WhatsAppMessageID, "X", "")
	app.handleIncomingReaction(other, "15550001111", "wamid.BBFQIAEhgU"+suffix, "X", "")
	assert.False(t, hasReaction(), "another tenant's reaction must not apply")

	app.handleIncomingReaction(victim, "15550002222", "wamid.BBFQIAEhgU"+suffix, "Y", "")
	assert.True(t, hasReaction(), "own organization's reaction applies")
}

// A phone number ID is unique only per organization. When another
// organization's account has the same phone number ID, a webhook signed with
// the owner's App Secret goes to the owner. An unsigned one never goes to an
// account with an App Secret: it goes to the account without one, or is
// refused when there is none.
func TestWebhookAccountForPhone_SharedPhoneID(t *testing.T) {
	app := webhookTestApp(t)
	body := []byte(`{"object":"whatsapp_business_account"}`)

	for _, otherSecret := range []string{"", "junk-secret"} {
		owner := authTestAccount(t, app, "owner-secret", "")
		other := authTestAccount(t, app, otherSecret, "")
		require.NoError(t, app.DB.Model(other).Update("phone_id", owner.PhoneID).Error)

		got, refuse := app.webhookAccountForPhone(owner.PhoneID, body, signBody(body, "owner-secret"))
		require.Zero(t, refuse)
		require.NotNil(t, got)
		assert.Equal(t, owner.ID, got.ID, "signed by the owner (other secret %q)", otherSecret)

		got, refuse = app.webhookAccountForPhone(owner.PhoneID, body, nil)
		if otherSecret == "" {
			require.Zero(t, refuse)
			require.NotNil(t, got)
			assert.Equal(t, other.ID, got.ID, "unsigned goes to the account without a secret")
		} else {
			assert.Equal(t, fasthttp.StatusForbidden, refuse, "unsigned, every account has a secret")
		}
	}

	got, refuse := app.webhookAccountForPhone("no-such-phone-"+uuid.New().String()[:8], body, nil)
	assert.Zero(t, refuse)
	assert.Nil(t, got)
}

// Several accounts can carry one WABA ID, and nothing checks that the ID is
// really theirs. A tenant entering another's WABA ID with a wrong App Secret
// must not block that tenant's template updates, and must not receive them.
func TestAuthorizeWebhook_SharedWABA(t *testing.T) {
	app := webhookTestApp(t)
	waba := "shared-waba-" + uuid.New().String()[:8]
	owner := authTestAccount(t, app, "owner-secret", waba)
	authTestAccount(t, app, "junk-secret", waba)
	payload, body := authPayload(t, `{"object":"whatsapp_business_account","entry":[{"id":"`+waba+`","changes":[
		{"field":"message_template_status_update","value":{"event":"APPROVED","message_template_name":"t","message_template_language":"en"}}]}]}`)

	auth, refuse := app.authorizeWebhook(body, signBody(body, "owner-secret"), payload)
	require.Zero(t, refuse)
	require.Len(t, auth.byWABA[waba], 1)
	assert.Equal(t, owner.ID, auth.byWABA[waba][0].ID)

	_, refuse = app.authorizeWebhook(body, nil, payload)
	assert.Equal(t, fasthttp.StatusForbidden, refuse, "unsigned")
	_, refuse = app.authorizeWebhook(body, signBody(body, "wrong"), payload)
	assert.Equal(t, fasthttp.StatusForbidden, refuse, "signed by no account")
}

// An orphaned business-initiated call event only touches the call logs of
// the account it came from.
func TestHandleOrphanedOutgoingCallEvent_OnlyOwnAccountsCalls(t *testing.T) {
	app := webhookTestApp(t)
	victim := authTestAccount(t, app, "", "")
	other := authTestAccount(t, app, "", "")
	contact := models.Contact{BaseModel: models.BaseModel{ID: uuid.New()}, OrganizationID: victim.OrganizationID, PhoneNumber: "91888" + uuid.New().String()[:8]}
	require.NoError(t, app.DB.Create(&contact).Error)
	callLog := models.CallLog{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  victim.OrganizationID,
		WhatsAppAccount: victim.Name,
		ContactID:       contact.ID,
		WhatsAppCallID:  "wacid." + uuid.New().String(),
		Status:          models.CallStatusRinging,
	}
	require.NoError(t, app.DB.Create(&callLog).Error)

	app.handleOrphanedOutgoingCallEvent(other, callLog.WhatsAppCallID, "terminate", 30)
	var got models.CallLog
	require.NoError(t, app.DB.First(&got, callLog.ID).Error)
	assert.Equal(t, models.CallStatusRinging, got.Status, "another account's event must not apply")

	app.handleOrphanedOutgoingCallEvent(victim, callLog.WhatsAppCallID, "terminate", 30)
	require.NoError(t, app.DB.First(&got, callLog.ID).Error)
	assert.NotEqual(t, models.CallStatusRinging, got.Status, "own account's event applies")
}

func TestCallSessionBelongsTo(t *testing.T) {
	t.Parallel()
	org := uuid.New()
	acc := &models.WhatsAppAccount{OrganizationID: org, Name: "a"}
	assert.True(t, callSessionBelongsTo(&calling.CallSession{OrganizationID: org, AccountName: "a"}, acc))
	assert.False(t, callSessionBelongsTo(&calling.CallSession{OrganizationID: org, AccountName: "b"}, acc))
	assert.False(t, callSessionBelongsTo(&calling.CallSession{OrganizationID: uuid.New(), AccountName: "a"}, acc))
}
