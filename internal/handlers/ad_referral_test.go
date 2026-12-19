package handlers

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/config"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The ctwa_clid from Meta's Click-to-WhatsApp example in the text message
// webhook reference.
const testCtwaClid = "Aff-n8ZTODiE79d22KtAwQKj9e_mIEOOj27vDVwFjN80dp4_0NiNhEgpGo0AHemvuSoifXaytfTzcchptiErTKCqTrJ5nW1h7IHYeYymGb5K5J5iTROpBhWAGaIAeUzHL50"

// adMessage decodes an inbound message the way WebhookHandler does. The JSON
// follows Meta's example of a message sent from a Click-to-WhatsApp ad.
// Without clickID the referral has no ctwa_clid, as for a WhatsApp Status ad.
func adMessage(t *testing.T, from, clickID string) IncomingTextMessage {
	t.Helper()

	referral := map[string]any{
		"source_url":      "https://fb.me/3cr4Wqqkv",
		"source_id":       "120226305854810726",
		"source_type":     "ad",
		"body":            "Summer Succulents are here!",
		"headline":        "Chat with us",
		"media_type":      "image",
		"image_url":       "https://scontent.xx.fbcdn.net/v/t45.1-ad-image",
		"welcome_message": map[string]any{"text": "Hi there! Let us know how we can help!"},
	}
	if clickID != "" {
		referral["ctwa_clid"] = clickID
	}
	raw, err := json.Marshal(map[string]any{
		"referral":  referral,
		"from":      from,
		"id":        "wamid.ad_" + uuid.New().String()[:8],
		"timestamp": "1750275992",
		"type":      "text",
		"text":      map[string]any{"body": "Can I get more info about this?"},
	})
	require.NoError(t, err)

	var msg IncomingTextMessage
	require.NoError(t, json.Unmarshal(raw, &msg))
	return msg
}

// newAdReferralTestApp returns a processor test app with an org, an account,
// and a contact whose metadata already holds a key set by someone else.
func newAdReferralTestApp(t *testing.T) (*App, *models.Organization, *models.WhatsAppAccount, *models.Contact) {
	t.Helper()

	app := newProcessorTestApp(t)
	if app.Redis == nil {
		t.Skip("TEST_REDIS_URL not set, skipping incoming message test")
	}
	// The account lookup decrypts secrets with the app's encryption key.
	app.Config = &config.Config{App: config.AppConfig{EncryptionKey: "test-encryption-key-32-bytes-long"}}
	org, account := createProcessorTestOrg(t, app)

	contact := &models.Contact{
		BaseModel:      models.BaseModel{ID: uuid.New()},
		OrganizationID: org.ID,
		PhoneNumber:    "1650555" + uuid.New().String()[:4],
		ProfileName:    "Sheena Nelson",
		Metadata:       models.JSONB{"plan": "gold"},
	}
	require.NoError(t, app.DB.Create(contact).Error)
	return app, org, account, contact
}

func findIncomingMessage(t *testing.T, app *App, wamid string) models.Message {
	t.Helper()

	var message models.Message
	require.NoError(t, app.DB.Where("whats_app_message_id = ?", wamid).First(&message).Error)
	return message
}

func reloadContact(t *testing.T, app *App, id uuid.UUID) models.Contact {
	t.Helper()

	var contact models.Contact
	require.NoError(t, app.DB.Where("id = ?", id).First(&contact).Error)
	return contact
}

// Meta sends the referral only on the message that came from the ad, so it
// has to be stored when that message arrives.
func TestProcessIncomingMessage_StoresAdReferral(t *testing.T) {
	app, _, account, contact := newAdReferralTestApp(t)
	msg := adMessage(t, contact.PhoneNumber, testCtwaClid)

	app.processIncomingMessageFull(account.PhoneID, msg, "Sheena Nelson")
	app.WaitForBackgroundTasks()

	// The message keeps Meta's referral object as it arrived.
	message := findIncomingMessage(t, app, msg.ID)
	referral, ok := message.Metadata["referral"].(map[string]any)
	require.True(t, ok, "message metadata should have a referral object, got %v", message.Metadata)
	assert.Equal(t, testCtwaClid, referral["ctwa_clid"])
	assert.Equal(t, "120226305854810726", referral["source_id"])
	assert.Equal(t, "https://scontent.xx.fbcdn.net/v/t45.1-ad-image", referral["image_url"])
	assert.Equal(t, map[string]any{"text": "Hi there! Let us know how we can help!"}, referral["welcome_message"])

	// The contact gets a flat copy as its latest ad referral. The key that
	// was already there survives.
	updated := reloadContact(t, app, contact.ID)
	assert.Equal(t, "gold", updated.Metadata["plan"])
	adReferral, ok := updated.Metadata["ad_referral"].(map[string]any)
	require.True(t, ok, "contact metadata should have ad_referral, got %v", updated.Metadata)
	assert.Equal(t, testCtwaClid, adReferral["ctwa_clid"])
	assert.Equal(t, "Chat with us", adReferral["headline"])
	assert.Equal(t, "120226305854810726", adReferral["source_id"])
	assert.Equal(t, "Hi there! Let us know how we can help!", adReferral["welcome_message"])
	assert.NotContains(t, adReferral, "image_url", "signed CDN links expire, so the contact copy leaves them out")

	// received_at is when the user sent the message, from its timestamp.
	assert.Equal(t, time.Unix(1750275992, 0).UTC().Format(time.RFC3339), adReferral["received_at"])
}

// External systems need the click ID in the message.incoming webhook to
// report conversions back to Meta.
func TestProcessIncomingMessage_WebhookIncludesAdReferral(t *testing.T) {
	app, org, account, contact := newAdReferralTestApp(t)

	var mu sync.Mutex
	var rawBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		rawBody = body
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	require.NoError(t, app.DB.Create(&models.Webhook{
		BaseModel:      models.BaseModel{ID: uuid.New()},
		OrganizationID: org.ID,
		Name:           "ad-referral-webhook",
		URL:            server.URL,
		Events:         models.StringArray{"message.incoming"},
		IsActive:       true,
	}).Error)

	msg := adMessage(t, contact.PhoneNumber, testCtwaClid)
	app.processIncomingMessageFull(account.PhoneID, msg, "Sheena Nelson")
	app.WaitForBackgroundTasks()

	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, rawBody, "webhook should have been called")

	var payload struct {
		Event string `json:"event"`
		Data  struct {
			Referral map[string]any `json:"referral"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rawBody, &payload))
	assert.Equal(t, "message.incoming", payload.Event)
	require.NotNil(t, payload.Data.Referral, "payload should carry the referral: %s", rawBody)
	assert.Equal(t, testCtwaClid, payload.Data.Referral["ctwa_clid"])
	assert.Equal(t, "120226305854810726", payload.Data.Referral["source_id"])
	assert.Equal(t, "ad", payload.Data.Referral["source_type"])
}

// WhatsApp leaves out ctwa_clid for ads shown in WhatsApp Status. The rest of
// the referral is still worth keeping.
func TestProcessIncomingMessage_StoresAdReferralWithoutClickID(t *testing.T) {
	app, _, account, contact := newAdReferralTestApp(t)
	msg := adMessage(t, contact.PhoneNumber, "")

	app.processIncomingMessageFull(account.PhoneID, msg, "Sheena Nelson")
	app.WaitForBackgroundTasks()

	message := findIncomingMessage(t, app, msg.ID)
	referral, ok := message.Metadata["referral"].(map[string]any)
	require.True(t, ok, "message metadata should have a referral object, got %v", message.Metadata)
	assert.Equal(t, "120226305854810726", referral["source_id"])
	assert.NotContains(t, referral, "ctwa_clid")

	adReferral, ok := reloadContact(t, app, contact.ID).Metadata["ad_referral"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, "Chat with us", adReferral["headline"])
	assert.NotContains(t, adReferral, "ctwa_clid")
}

// A normal message must not add referral keys anywhere.
func TestProcessIncomingMessage_NoReferralLeavesMetadataAlone(t *testing.T) {
	app, org, account, contact := newAdReferralTestApp(t)

	var mu sync.Mutex
	var rawBody []byte
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		rawBody = body
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	require.NoError(t, app.DB.Create(&models.Webhook{
		BaseModel:      models.BaseModel{ID: uuid.New()},
		OrganizationID: org.ID,
		Name:           "no-referral-webhook",
		URL:            server.URL,
		Events:         models.StringArray{"message.incoming"},
		IsActive:       true,
	}).Error)

	var msg IncomingTextMessage
	require.NoError(t, json.Unmarshal([]byte(`{
		"from": "`+contact.PhoneNumber+`",
		"id": "wamid.plain_`+uuid.New().String()[:8]+`",
		"timestamp": "1750275992",
		"type": "text",
		"text": {"body": "Hello"}
	}`), &msg))

	app.processIncomingMessageFull(account.PhoneID, msg, "Sheena Nelson")
	app.WaitForBackgroundTasks()

	message := findIncomingMessage(t, app, msg.ID)
	assert.NotContains(t, message.Metadata, "referral")

	updated := reloadContact(t, app, contact.ID)
	assert.Equal(t, models.JSONB{"plan": "gold"}, updated.Metadata)

	mu.Lock()
	defer mu.Unlock()
	require.NotEmpty(t, rawBody, "webhook should have been called")
	var payload struct {
		Data map[string]any `json:"data"`
	}
	require.NoError(t, json.Unmarshal(rawBody, &payload))
	assert.NotContains(t, payload.Data, "referral")
}

// Meta can deliver an older ad message after a newer one, for example when
// it retries a webhook. The contact must keep the ad the user tapped last,
// while the older message still keeps its own referral.
func TestProcessIncomingMessage_OlderAdReferralDoesNotReplaceNewer(t *testing.T) {
	app, _, account, contact := newAdReferralTestApp(t)

	newer := adMessage(t, contact.PhoneNumber, "clid-newer")
	newer.Timestamp = "1750276000"
	older := adMessage(t, contact.PhoneNumber, "clid-older")
	older.Timestamp = "1750275000"

	app.processIncomingMessageFull(account.PhoneID, newer, "Sheena Nelson")
	app.processIncomingMessageFull(account.PhoneID, older, "Sheena Nelson")
	app.WaitForBackgroundTasks()

	updated := reloadContact(t, app, contact.ID)
	adReferral, ok := updated.Metadata["ad_referral"].(map[string]any)
	require.True(t, ok, "contact metadata should have ad_referral, got %v", updated.Metadata)
	assert.Equal(t, "clid-newer", adReferral["ctwa_clid"])
	assert.Equal(t, time.Unix(1750276000, 0).UTC().Format(time.RFC3339), adReferral["received_at"])

	message := findIncomingMessage(t, app, older.ID)
	referral, ok := message.Metadata["referral"].(map[string]any)
	require.True(t, ok, "older message should keep its referral, got %v", message.Metadata)
	assert.Equal(t, "clid-older", referral["ctwa_clid"])
}

// Postgres jsonb can't store a NUL character. One in the ad's text must not
// stop the message from being saved.
func TestProcessIncomingMessage_AdReferralWithNULIsSaved(t *testing.T) {
	app, _, account, contact := newAdReferralTestApp(t)

	raw, err := json.Marshal(map[string]any{
		"referral": map[string]any{
			"source_id":   "120226305854810726",
			"source_type": "ad",
			"body":        "Summer\x00 Succulents",
			"ctwa_clid":   testCtwaClid,
		},
		"from":      contact.PhoneNumber,
		"id":        "wamid.nul_" + uuid.New().String()[:8],
		"timestamp": "1750275992",
		"type":      "text",
		"text":      map[string]any{"body": "Hi"},
	})
	require.NoError(t, err)
	var msg IncomingTextMessage
	require.NoError(t, json.Unmarshal(raw, &msg))

	app.processIncomingMessageFull(account.PhoneID, msg, "Sheena Nelson")
	app.WaitForBackgroundTasks()

	message := findIncomingMessage(t, app, msg.ID)
	referral, ok := message.Metadata["referral"].(map[string]any)
	require.True(t, ok, "message metadata should have a referral object, got %v", message.Metadata)
	assert.Equal(t, "Summer Succulents", referral["body"])

	updated := reloadContact(t, app, contact.ID)
	adReferral, ok := updated.Metadata["ad_referral"].(map[string]any)
	require.True(t, ok, "contact metadata should have ad_referral, got %v", updated.Metadata)
	assert.Equal(t, testCtwaClid, adReferral["ctwa_clid"])
}
