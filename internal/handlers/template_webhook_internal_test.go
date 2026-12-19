package handlers

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTemplateStatusForEvent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		event  string
		status string
		ok     bool
	}{
		{"APPROVED", "APPROVED", true},
		{"REJECTED", "REJECTED", true},
		{"PENDING", "PENDING", true},
		{"PAUSED", "PAUSED", true},
		{"DISABLED", "DISABLED", true},
		{"IN_APPEAL", "IN_APPEAL", true},
		{"ARCHIVED", "ARCHIVED", true},
		{"DELETED", "DELETED", true},
		{"PENDING_DELETION", "PENDING_DELETION", true},
		{"LIMIT_EXCEEDED", "LIMIT_EXCEEDED", true},
		// The template can be sent again.
		{"REINSTATED", "APPROVED", true},
		// Not statuses: the template keeps the one it has.
		{"FLAGGED", "", false},
		{"LOCKED", "", false},
		{"UNARCHIVED", "", false},
		{"SOMETHING_NEW", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.event, func(t *testing.T) {
			status, ok := templateStatusForEvent(tt.event)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.status, status)
		})
	}
}

// Meta sends the time it sent the webhook in entry.time.
func TestWebhookPayload_DecodesEntryTime(t *testing.T) {
	t.Parallel()

	var payload WebhookPayload
	require.NoError(t, json.Unmarshal([]byte(`{
		"object": "whatsapp_business_account",
		"entry": [{"id": "123", "time": 1751247548, "changes": []}]
	}`), &payload))
	require.Len(t, payload.Entry, 1)
	assert.Equal(t, int64(1751247548), payload.Entry[0].Time)
}

func newTemplateWebhookTest(t *testing.T, status string) (*App, *models.WhatsAppAccount, *models.Template) {
	t.Helper()

	app := newProcessorTestApp(t)
	org, account := createProcessorTestOrg(t, app)
	tmpl := &models.Template{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  org.ID,
		WhatsAppAccount: account.Name,
		Name:            "webhook_" + uuid.New().String()[:8],
		Language:        "en",
		Category:        "MARKETING",
		Status:          status,
		BodyContent:     "Hello {{1}}",
	}
	require.NoError(t, app.DB.Create(tmpl).Error)
	return app, account, tmpl
}

func templateStatus(t *testing.T, app *App, id uuid.UUID) string {
	t.Helper()

	var tmpl models.Template
	require.NoError(t, app.DB.First(&tmpl, "id = ?", id).Error)
	return tmpl.Status
}

// A reinstated template can be sent again, and sending requires APPROVED.
func TestProcessTemplateStatusUpdate_ReinstatedIsApproved(t *testing.T) {
	app, account, tmpl := newTemplateWebhookTest(t, "DISABLED")

	app.processTemplateStatusUpdate(account.BusinessID, "REINSTATED", tmpl.Name, tmpl.Language, "NONE", 1751247548)

	assert.Equal(t, "APPROVED", templateStatus(t, app, tmpl.ID))
}

// FLAGGED warns that the template may be disabled. It is still approved and
// sendable, so its status must not change.
func TestProcessTemplateStatusUpdate_FlaggedKeepsStatus(t *testing.T) {
	app, account, tmpl := newTemplateWebhookTest(t, "APPROVED")

	app.processTemplateStatusUpdate(account.BusinessID, "FLAGGED", tmpl.Name, tmpl.Language, "NONE", 1751247548)

	assert.Equal(t, "APPROVED", templateStatus(t, app, tmpl.ID))
}

// Webhooks can arrive out of order. One older than the last one applied
// must not replace the newer status.
func TestProcessTemplateStatusUpdate_IgnoresOlderEvent(t *testing.T) {
	app, account, tmpl := newTemplateWebhookTest(t, "PENDING")

	app.processTemplateStatusUpdate(account.BusinessID, "APPROVED", tmpl.Name, tmpl.Language, "NONE", 1751247600)
	assert.Equal(t, "APPROVED", templateStatus(t, app, tmpl.ID))

	app.processTemplateStatusUpdate(account.BusinessID, "PENDING", tmpl.Name, tmpl.Language, "NONE", 1751247500)
	assert.Equal(t, "APPROVED", templateStatus(t, app, tmpl.ID), "an older webhook must be ignored")

	app.processTemplateStatusUpdate(account.BusinessID, "PAUSED", tmpl.Name, tmpl.Language, "NONE", 1751247700)
	assert.Equal(t, "PAUSED", templateStatus(t, app, tmpl.ID), "a newer webhook must apply")
}

// A webhook without entry.time can't be ordered, so it still applies.
func TestProcessTemplateStatusUpdate_AppliesEventWithoutTime(t *testing.T) {
	app, account, tmpl := newTemplateWebhookTest(t, "PENDING")

	app.processTemplateStatusUpdate(account.BusinessID, "APPROVED", tmpl.Name, tmpl.Language, "NONE", 1751247600)
	app.processTemplateStatusUpdate(account.BusinessID, "rejected", tmpl.Name, tmpl.Language, "INVALID_FORMAT", 0)

	assert.Equal(t, "REJECTED", templateStatus(t, app, tmpl.ID))
}
