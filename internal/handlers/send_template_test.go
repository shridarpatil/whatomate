package handlers_test

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/handlers"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
)

// createTestTemplate creates an approved template in the database.
func createTestTemplate(t *testing.T, app *handlers.App, orgID uuid.UUID, accountName string) *models.Template {
	t.Helper()
	tpl := &models.Template{
		BaseModel:       models.BaseModel{ID: uuid.New()},
		OrganizationID:  orgID,
		WhatsAppAccount: accountName,
		Name:            "order_confirm_" + uuid.New().String()[:8],
		DisplayName:     "Order Confirmation",
		MetaTemplateID:  "meta-" + uuid.New().String()[:8],
		Category:        "UTILITY",
		Language:        "en",
		Status:          string(models.TemplateStatusApproved),
		BodyContent:     "Hello {{name}}! Your order {{order_id}} has been confirmed.",
	}
	require.NoError(t, app.DB.Create(tpl).Error)
	return tpl
}

func TestApp_SendTemplateMessage(t *testing.T) {
	t.Parallel()

	t.Run("success with contact_id and template params", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))
		tpl := createTestTemplate(t, app, org.ID, account.Name)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
			"template_params": map[string]string{
				"name":     "Alice",
				"order_id": "ORD-42",
			},
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data handlers.MessageResponse `json:"data"`
		}
		require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &resp))

		assert.Equal(t, contact.ID, resp.Data.ContactID)
		assert.Equal(t, models.DirectionOutgoing, resp.Data.Direction)
		assert.Equal(t, models.MessageTypeTemplate, resp.Data.MessageType)
		assert.Equal(t, account.Name, resp.Data.WhatsAppAccount)

		// Verify rendered body content
		contentMap, ok := resp.Data.Content.(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "Hello Alice! Your order ORD-42 has been confirmed.", contentMap["body"])

		// Wait for async send to complete before checking mock
		app.WaitForBackgroundTasks()

		// Verify message was sent to WhatsApp API
		require.Len(t, mockServer.sentMessages, 1)
		sentMsg := mockServer.sentMessages[0]
		assert.Equal(t, "template", sentMsg["type"])

		// Verify message was persisted in DB
		var dbMsg models.Message
		require.NoError(t, app.DB.Where("contact_id = ? AND message_type = ?", contact.ID, models.MessageTypeTemplate).First(&dbMsg).Error)
		assert.Equal(t, "Hello Alice! Your order ORD-42 has been confirmed.", dbMsg.Content)
		assert.Equal(t, tpl.Name, dbMsg.TemplateName)
	})

	t.Run("success without params", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))

		// Template with no params
		tpl := &models.Template{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			WhatsAppAccount: account.Name,
			Name:            "simple_greeting_" + uuid.New().String()[:8],
			DisplayName:     "Simple Greeting",
			Language:        "en",
			Status:          string(models.TemplateStatusApproved),
			BodyContent:     "Welcome to our service!",
		}
		require.NoError(t, app.DB.Create(tpl).Error)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data handlers.MessageResponse `json:"data"`
		}
		require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &resp))

		contentMap, ok := resp.Data.Content.(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "Welcome to our service!", contentMap["body"])
	})

	t.Run("success with template_id", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))
		tpl := createTestTemplate(t, app, org.ID, account.Name)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":  contact.ID.String(),
			"template_id": tpl.ID.String(),
			"template_params": map[string]string{
				"name":     "Bob",
				"order_id": "ORD-99",
			},
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data handlers.MessageResponse `json:"data"`
		}
		require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &resp))
		assert.Equal(t, models.MessageTypeTemplate, resp.Data.MessageType)

		contentMap, ok := resp.Data.Content.(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "Hello Bob! Your order ORD-99 has been confirmed.", contentMap["body"])
	})

	t.Run("success with account_name override", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))
		tpl := createTestTemplate(t, app, org.ID, account.Name)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
			"account_name":  account.Name,
			"template_params": map[string]string{
				"name":     "Charlie",
				"order_id": "ORD-77",
			},
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var resp struct {
			Data handlers.MessageResponse `json:"data"`
		}
		require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &resp))
		assert.Equal(t, account.Name, resp.Data.WhatsAppAccount)
	})

	t.Run("missing contact_id and phone_number", func(t *testing.T) {
		t.Parallel()
		app := newTestApp(t)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))

		req := testutil.NewJSONRequest(t, map[string]any{
			"template_name": "some_template",
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
	})

	t.Run("missing template_name and template_id", func(t *testing.T) {
		t.Parallel()
		app := newTestApp(t)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		contact := testutil.CreateTestContact(t, app.DB, org.ID)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id": contact.ID.String(),
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
	})

	t.Run("template not found", func(t *testing.T) {
		t.Parallel()
		app := newTestApp(t)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		contact := testutil.CreateTestContact(t, app.DB, org.ID)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": "nonexistent_template",
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))
	})

	t.Run("template not approved", func(t *testing.T) {
		t.Parallel()
		app := newTestApp(t)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		contact := testutil.CreateTestContact(t, app.DB, org.ID)

		tpl := &models.Template{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			WhatsAppAccount: "test-account",
			Name:            "pending_template_" + uuid.New().String()[:8],
			Language:        "en",
			Status:          string(models.TemplateStatusPending),
			BodyContent:     "Some content",
		}
		require.NoError(t, app.DB.Create(tpl).Error)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
	})

	t.Run("contact not found", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org.ID)
		tpl := createTestTemplate(t, app, org.ID, account.Name)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    uuid.New().String(),
			"template_name": tpl.Name,
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))
	})

	t.Run("missing required template params", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))
		tpl := createTestTemplate(t, app, org.ID, account.Name)

		// Send without required params — template has {{name}} and {{order_id}}
		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
			// no template_params
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
	})

	t.Run("invalid template_id format", func(t *testing.T) {
		t.Parallel()
		app := newTestApp(t)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		contact := testutil.CreateTestContact(t, app.DB, org.ID)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":  contact.ID.String(),
			"template_id": "not-a-uuid",
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
	})

	t.Run("invalid contact_id format", func(t *testing.T) {
		t.Parallel()
		app := newTestApp(t)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))

		tpl := &models.Template{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			WhatsAppAccount: "test-account",
			Name:            "test_tpl_" + uuid.New().String()[:8],
			Language:        "en",
			Status:          string(models.TemplateStatusApproved),
			BodyContent:     "Hello",
		}
		require.NoError(t, app.DB.Create(tpl).Error)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    "not-a-uuid",
			"template_name": tpl.Name,
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
	})

	t.Run("cross-org isolation - template from another org", func(t *testing.T) {
		t.Parallel()
		app := newTestApp(t)
		org1 := testutil.CreateTestOrganization(t, app.DB)
		org2 := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org1.ID)
		user := testutil.CreateTestUser(t, app.DB, org1.ID, testutil.WithRoleID(&adminRole.ID))
		contact := testutil.CreateTestContact(t, app.DB, org1.ID)

		// Template belongs to org2
		tpl := &models.Template{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org2.ID,
			WhatsAppAccount: "other-account",
			Name:            "other_org_tpl_" + uuid.New().String()[:8],
			Language:        "en",
			Status:          string(models.TemplateStatusApproved),
			BodyContent:     "Hello",
		}
		require.NoError(t, app.DB.Create(tpl).Error)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
		})
		testutil.SetAuthContext(req, org1.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))
	})

	t.Run("cross-org isolation - contact from another org", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org1 := testutil.CreateTestOrganization(t, app.DB)
		org2 := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org1.ID)
		user := testutil.CreateTestUser(t, app.DB, org1.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org1.ID)
		tpl := createTestTemplate(t, app, org1.ID, account.Name)

		// Contact belongs to org2
		contact := testutil.CreateTestContact(t, app.DB, org2.ID)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
		})
		testutil.SetAuthContext(req, org1.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))
	})

	t.Run("account_name not found", func(t *testing.T) {
		t.Parallel()
		app := newTestApp(t)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		contact := testutil.CreateTestContact(t, app.DB, org.ID)

		tpl := &models.Template{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			WhatsAppAccount: "some-account",
			Name:            "tpl_" + uuid.New().String()[:8],
			Language:        "en",
			Status:          string(models.TemplateStatusApproved),
			BodyContent:     "Hello",
		}
		require.NoError(t, app.DB.Create(tpl).Error)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
			"account_name":  "nonexistent-account",
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
	})

	t.Run("response has correct MessageResponse shape", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))

		tpl := &models.Template{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			WhatsAppAccount: account.Name,
			Name:            "shape_test_" + uuid.New().String()[:8],
			Language:        "en",
			Status:          string(models.TemplateStatusApproved),
			BodyContent:     "Hello there!",
		}
		require.NoError(t, app.DB.Create(tpl).Error)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)

		// Verify the response has all MessageResponse fields
		var raw map[string]any
		require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &raw))
		data := raw["data"].(map[string]any)

		assert.NotEmpty(t, data["id"])
		assert.NotEmpty(t, data["contact_id"])
		assert.Equal(t, "outgoing", data["direction"])
		assert.Equal(t, "template", data["message_type"])
		assert.NotNil(t, data["content"])
		assert.NotEmpty(t, data["status"])
		assert.NotEmpty(t, data["created_at"])
		assert.NotEmpty(t, data["updated_at"])
	})

	t.Run("template with buttons stores interactive_data", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))

		// Create template with buttons
		tpl := &models.Template{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			WhatsAppAccount: account.Name,
			Name:            "btn_tpl_" + uuid.New().String()[:8],
			DisplayName:     "Button Template",
			Language:        "en",
			Status:          string(models.TemplateStatusApproved),
			BodyContent:     "Would you like to proceed?",
			Buttons: models.JSONBArray{
				map[string]any{"type": "QUICK_REPLY", "text": "Yes"},
				map[string]any{"type": "QUICK_REPLY", "text": "No"},
			},
		}
		require.NoError(t, app.DB.Create(tpl).Error)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		// Verify response includes interactive_data with buttons
		var raw map[string]any
		require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &raw))
		data := raw["data"].(map[string]any)

		interactiveData, ok := data["interactive_data"].(map[string]any)
		require.True(t, ok, "interactive_data should be present for template with buttons")
		assert.Equal(t, "button", interactiveData["type"])

		buttons, ok := interactiveData["buttons"].([]any)
		require.True(t, ok, "buttons should be an array")
		assert.Len(t, buttons, 2)

		btn0 := buttons[0].(map[string]any)
		assert.Equal(t, "QUICK_REPLY", btn0["type"])
		assert.Equal(t, "Yes", btn0["text"])

		btn1 := buttons[1].(map[string]any)
		assert.Equal(t, "No", btn1["text"])

		// Verify persisted in DB
		var dbMsg models.Message
		require.NoError(t, app.DB.Where("contact_id = ? AND message_type = ?", contact.ID, models.MessageTypeTemplate).First(&dbMsg).Error)
		assert.NotNil(t, dbMsg.InteractiveData)
		assert.Equal(t, "button", dbMsg.InteractiveData["type"])
	})

	// --- TEXT header parameter (header_params field) ---

	// createTestTemplateWithHeader builds an approved template with a TEXT
	// header that has a {{var}} (named for clarity; positional is exercised
	// separately by the unit tests on BuildTemplateComponents).
	createTestTemplateWithHeader := func(t *testing.T, app *handlers.App, orgID uuid.UUID, accountName string) *models.Template {
		t.Helper()
		tpl := &models.Template{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  orgID,
			WhatsAppAccount: accountName,
			Name:            "seasonal_" + uuid.New().String()[:8],
			DisplayName:     "Seasonal Promo",
			MetaTemplateID:  "meta-" + uuid.New().String()[:8],
			Category:        "MARKETING",
			Language:        "en",
			Status:          string(models.TemplateStatusApproved),
			HeaderType:      "TEXT",
			HeaderContent:   "Our {{season}} sale",
			BodyContent:     "Hi {{name}}, use code {{code}}.",
		}
		require.NoError(t, app.DB.Create(tpl).Error)
		return tpl
	}

	t.Run("header_params forwards a TEXT header value to Meta", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))
		tpl := createTestTemplateWithHeader(t, app, org.ID, account.Name)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
			"header_params": map[string]string{"season": "Summer"},
			"template_params": map[string]string{
				"name": "Alice",
				"code": "SAVE20",
			},
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		app.WaitForBackgroundTasks()

		require.Len(t, mockServer.sentMessages, 1)
		tplPayload := mockServer.sentMessages[0]["template"].(map[string]any)
		components := tplPayload["components"].([]any)

		// Find the header component and assert it carries the supplied value.
		var headerComp map[string]any
		for _, c := range components {
			if m := c.(map[string]any); m["type"] == "header" {
				headerComp = m
				break
			}
		}
		require.NotNil(t, headerComp, "expected a header component in the Meta payload")
		params := headerComp["parameters"].([]any)
		require.Len(t, params, 1)
		p0 := params[0].(map[string]any)
		assert.Equal(t, "text", p0["type"])
		assert.Equal(t, "Summer", p0["text"])
		assert.Equal(t, "season", p0["parameter_name"], "named templates include parameter_name")

		// The resolved header is stored so the chat bubble can show it (#450).
		var dbMsg models.Message
		require.NoError(t, app.DB.Where("contact_id = ? AND message_type = ?", contact.ID, models.MessageTypeTemplate).First(&dbMsg).Error)
		require.NotNil(t, dbMsg.InteractiveData)
		assert.Equal(t, "Our Summer sale", dbMsg.InteractiveData["header"])
		assert.Nil(t, dbMsg.InteractiveData["buttons"], "template has no buttons")
	})

	t.Run("header_params falls back to template_params lookup", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))
		tpl := createTestTemplateWithHeader(t, app, org.ID, account.Name)

		// header_params omitted entirely — value supplied in template_params
		// under the same variable name. Convenient for named templates where
		// the header variable name is unique.
		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
			"template_params": map[string]string{
				"season": "Winter",
				"name":   "Bob",
				"code":   "SAVE15",
			},
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		app.WaitForBackgroundTasks()

		require.Len(t, mockServer.sentMessages, 1)
		tplPayload := mockServer.sentMessages[0]["template"].(map[string]any)
		components := tplPayload["components"].([]any)

		var headerComp map[string]any
		for _, c := range components {
			if m := c.(map[string]any); m["type"] == "header" {
				headerComp = m
				break
			}
		}
		require.NotNil(t, headerComp)
		params := headerComp["parameters"].([]any)
		assert.Equal(t, "Winter", params[0].(map[string]any)["text"])
	})

	t.Run("missing header value 400s before reaching Meta", func(t *testing.T) {
		t.Parallel()
		// No mock — request should fail validation before any send.
		app := newTestApp(t)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := testutil.CreateTestWhatsAppAccount(t, app.DB, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))
		tpl := createTestTemplateWithHeader(t, app, org.ID, account.Name)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
			// header value missing in both maps
			"template_params": map[string]string{
				"name": "Alice",
				"code": "SAVE20",
			},
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		testutil.AssertErrorResponse(t, req, fasthttp.StatusBadRequest, "header parameter")
	})

	t.Run("template without buttons has no interactive_data", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		adminRole := testutil.CreateAdminRole(t, app.DB, org.ID)
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&adminRole.ID))
		account := createTestAccount(t, app, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))

		tpl := &models.Template{
			BaseModel:       models.BaseModel{ID: uuid.New()},
			OrganizationID:  org.ID,
			WhatsAppAccount: account.Name,
			Name:            "no_btn_tpl_" + uuid.New().String()[:8],
			Language:        "en",
			Status:          string(models.TemplateStatusApproved),
			BodyContent:     "Simple message",
		}
		require.NoError(t, app.DB.Create(tpl).Error)

		req := testutil.NewJSONRequest(t, map[string]any{
			"contact_id":    contact.ID.String(),
			"template_name": tpl.Name,
		})
		testutil.SetAuthContext(req, org.ID, user.ID)

		err := app.SendTemplateMessage(req)
		require.NoError(t, err)
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

		var raw map[string]any
		require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &raw))
		data := raw["data"].(map[string]any)

		// interactive_data should be absent (omitempty) or nil
		_, hasInteractive := data["interactive_data"]
		assert.False(t, hasInteractive, "interactive_data should not be present for template without buttons")
	})
}

func TestApp_SendTemplateMessage_Permissions(t *testing.T) {
	t.Parallel()

	templateBody := func(contactID uuid.UUID, tplName string) map[string]any {
		return map[string]any{
			"contact_id":      contactID.String(),
			"template_name":   tplName,
			"template_params": map[string]string{"name": "Alice", "order_id": "ORD-1"},
		}
	}

	t.Run("no chat:write is forbidden", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		role := testutil.CreateTestRoleWithKeys(t, app.DB, org.ID, "read only", []string{"chat:read", "contacts:read"})
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&role.ID))
		account := createTestAccount(t, app, org.ID)
		contact := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))
		tpl := createTestTemplate(t, app, org.ID, account.Name)

		req := testutil.NewJSONRequest(t, templateBody(contact.ID, tpl.Name))
		testutil.SetAuthContext(req, org.ID, user.ID)
		require.NoError(t, app.SendTemplateMessage(req))
		assert.Equal(t, fasthttp.StatusForbidden, testutil.GetResponseStatusCode(req))
		app.WaitForBackgroundTasks()
		assert.Empty(t, mockServer.sentMessages)
	})

	t.Run("without contacts:read only assigned contacts", func(t *testing.T) {
		t.Parallel()
		mockServer := newMockWhatsAppServer()
		defer mockServer.close()

		app := newMsgTestApp(t, mockServer)
		org := testutil.CreateTestOrganization(t, app.DB)
		role := testutil.CreateTestRoleWithKeys(t, app.DB, org.ID, "chat assigned", []string{"chat:read", "chat:write"})
		user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&role.ID))
		account := createTestAccount(t, app, org.ID)
		tpl := createTestTemplate(t, app, org.ID, account.Name)
		unassigned := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))
		assigned := testutil.CreateTestContactWith(t, app.DB, org.ID, testutil.WithContactAccount(account.Name))
		require.NoError(t, app.DB.Model(assigned).Update("assigned_user_id", user.ID).Error)

		req := testutil.NewJSONRequest(t, templateBody(unassigned.ID, tpl.Name))
		testutil.SetAuthContext(req, org.ID, user.ID)
		require.NoError(t, app.SendTemplateMessage(req))
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))

		// Same contact addressed by phone number is also hidden.
		req = testutil.NewJSONRequest(t, map[string]any{
			"phone_number":    unassigned.PhoneNumber,
			"template_name":   tpl.Name,
			"template_params": map[string]string{"name": "Alice", "order_id": "ORD-1"},
		})
		testutil.SetAuthContext(req, org.ID, user.ID)
		require.NoError(t, app.SendTemplateMessage(req))
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))

		// A new number can't be used to create a contact.
		newPhone := "1555" + uuid.New().String()[:7]
		req = testutil.NewJSONRequest(t, map[string]any{
			"phone_number":    newPhone,
			"template_name":   tpl.Name,
			"template_params": map[string]string{"name": "Alice", "order_id": "ORD-1"},
		})
		testutil.SetAuthContext(req, org.ID, user.ID)
		require.NoError(t, app.SendTemplateMessage(req))
		assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))
		var created int64
		app.DB.Model(&models.Contact{}).Where("organization_id = ? AND phone_number = ?", org.ID, newPhone).Count(&created)
		assert.Zero(t, created)

		req = testutil.NewJSONRequest(t, templateBody(assigned.ID, tpl.Name))
		testutil.SetAuthContext(req, org.ID, user.ID)
		require.NoError(t, app.SendTemplateMessage(req))
		assert.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
		app.WaitForBackgroundTasks()
		assert.Len(t, mockServer.sentMessages, 1)
	})
}

func TestApp_MarkMessageRead_RequiresChatRead(t *testing.T) {
	t.Parallel()
	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	user := testutil.CreateTestUser(t, app.DB, org.ID)

	req := testutil.NewJSONRequest(t, nil)
	testutil.SetAuthContext(req, org.ID, user.ID)
	testutil.SetPathParam(req, "id", uuid.New().String())
	require.NoError(t, app.MarkMessageRead(req))
	assert.Equal(t, fasthttp.StatusForbidden, testutil.GetResponseStatusCode(req))
}
