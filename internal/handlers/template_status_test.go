package handlers_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shridarpatil/whatomate/internal/handlers"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
)

// templateCreateServer answers a template create with the given status, the
// way Meta does: {"id": ..., "status": ..., "category": ...}.
func templateCreateServer(t *testing.T, status string, beforeReply func()) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if beforeReply != nil {
			beforeReply()
		}
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"id":       "1689556908129835",
			"status":   status,
			"category": "MARKETING",
		})
	}))
}

// Meta can reject a template while it checks the category, before any
// review. The create response then carries "status": "REJECTED", and Meta
// says to read rejected_reason rather than wait for a webhook. The template
// must not be stored as PENDING.
func TestApp_SubmitTemplate_StoresStatusReturnedByMeta(t *testing.T) {
	t.Parallel()

	for _, status := range []string{"REJECTED", "APPROVED", "PENDING"} {
		t.Run(status, func(t *testing.T) {
			t.Parallel()

			server := templateCreateServer(t, status, nil)
			defer server.Close()
			app := newTemplateTestApp(t, server)

			org := testutil.CreateTestOrganization(t, app.DB)
			user := createAdminUser(t, app, org.ID)
			account := testutil.CreateTestWhatsAppAccount(t, app.DB, org.ID)
			tmpl := createTestTemplateInDB(t, app, org.ID, account.Name, "status_from_meta", "DRAFT")
			tmpl.SampleValues = models.JSONBArray{
				map[string]any{"component": "body", "index": 1, "value": "John"},
			}
			require.NoError(t, app.DB.Save(tmpl).Error)

			req := testutil.NewJSONRequest(t, nil)
			testutil.SetAuthContext(req, org.ID, user.ID)
			testutil.SetPathParam(req, "id", tmpl.ID.String())

			require.NoError(t, app.SubmitTemplate(req))
			require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

			var resp struct {
				Data struct {
					Status string `json:"status"`
				} `json:"data"`
			}
			require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &resp))
			assert.Equal(t, status, resp.Data.Status)

			var stored models.Template
			require.NoError(t, app.DB.First(&stored, "id = ?", tmpl.ID).Error)
			assert.Equal(t, status, stored.Status)
			assert.Equal(t, "1689556908129835", stored.MetaTemplateID)
		})
	}
}

// A status webhook can be handled while SubmitTemplate is still waiting for
// Meta's reply. Saving the template afterwards must not overwrite the status
// the webhook wrote with the older status from the create response.
func TestApp_SubmitTemplate_KeepsStatusWrittenByWebhookDuringSubmit(t *testing.T) {
	t.Parallel()

	var app *handlers.App
	var tmpl *models.Template
	var account *models.WhatsAppAccount

	server := templateCreateServer(t, "PENDING", func() {
		body := fmt.Sprintf(`{
			"object": "whatsapp_business_account",
			"entry": [{
				"id": %q,
				"time": 1751247548,
				"changes": [{
					"field": "message_template_status_update",
					"value": {
						"event": "REJECTED",
						"message_template_id": 1689556908129835,
						"message_template_name": %q,
						"message_template_language": %q,
						"reason": "INVALID_FORMAT",
						"message_template_category": "MARKETING"
					}
				}]
			}]
		}`, account.BusinessID, tmpl.Name, tmpl.Language)

		req := testutil.NewRequest(t)
		req.RequestCtx.Request.Header.SetMethod("POST")
		req.RequestCtx.Request.Header.SetContentType("application/json")
		req.RequestCtx.Request.SetBody([]byte(body))
		require.NoError(t, app.WebhookHandler(req))

		// The webhook updates the row in a goroutine. Wait for it, so the
		// create response below is guaranteed to arrive after it.
		require.Eventually(t, func() bool {
			var current models.Template
			return app.DB.First(&current, "id = ?", tmpl.ID).Error == nil && current.Status == "REJECTED"
		}, 2*time.Second, 10*time.Millisecond)
	})
	defer server.Close()
	app = newTemplateTestApp(t, server)

	org := testutil.CreateTestOrganization(t, app.DB)
	user := createAdminUser(t, app, org.ID)
	account = testutil.CreateTestWhatsAppAccount(t, app.DB, org.ID)
	tmpl = createTestTemplateInDB(t, app, org.ID, account.Name, "rejected_during_submit", "DRAFT")
	tmpl.SampleValues = models.JSONBArray{
		map[string]any{"component": "body", "index": 1, "value": "John"},
	}
	require.NoError(t, app.DB.Save(tmpl).Error)

	req := testutil.NewJSONRequest(t, nil)
	testutil.SetAuthContext(req, org.ID, user.ID)
	testutil.SetPathParam(req, "id", tmpl.ID.String())

	require.NoError(t, app.SubmitTemplate(req))
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

	var stored models.Template
	require.NoError(t, app.DB.First(&stored, "id = ?", tmpl.ID).Error)
	assert.Equal(t, "REJECTED", stored.Status)
	assert.Equal(t, "1689556908129835", stored.MetaTemplateID)
}
