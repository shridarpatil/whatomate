package handlers_test

import (
	"encoding/json"
	"testing"

	"github.com/nikyjain/whatomate/internal/handlers"
	"github.com/nikyjain/whatomate/internal/models"
	"github.com/nikyjain/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
)

func TestApp_CreateAccount_CopyCredentialsFrom(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	user := createAdminUser(t, app, org.ID)
	source := testutil.CreateTestWhatsAppAccount(t, app.DB, org.ID)
	require.NoError(t, app.DB.Model(source).Updates(map[string]any{
		"app_id": "source-app", "app_secret": "source-secret",
	}).Error)

	req := testutil.NewJSONRequest(t, map[string]any{
		"name":                  "copy-" + source.Name,
		"phone_id":              "copy-" + source.PhoneID,
		"business_id":           "waba-copy",
		"copy_credentials_from": source.ID.String(),
	})
	testutil.SetAuthContext(req, org.ID, user.ID)

	require.NoError(t, app.CreateAccount(req))
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

	var resp struct {
		Data handlers.AccountResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &resp))
	assert.True(t, resp.Data.HasAccessToken)
	assert.True(t, resp.Data.HasAppSecret)
	assert.Equal(t, "source-app", resp.Data.AppID)
	assert.Equal(t, "v18.0", resp.Data.APIVersion)

	var created models.WhatsAppAccount
	require.NoError(t, app.DB.First(&created, "id = ?", resp.Data.ID).Error)
	created.DecryptSecrets(app.Config.App.EncryptionKey)
	assert.Equal(t, "test-token", created.AccessToken)
	assert.Equal(t, "source-secret", created.AppSecret)
}

func TestApp_CreateAccount_CopyCredentialsFrom_ExplicitValuesWin(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	user := createAdminUser(t, app, org.ID)
	source := testutil.CreateTestWhatsAppAccount(t, app.DB, org.ID)

	req := testutil.NewJSONRequest(t, map[string]any{
		"name":                  "explicit-" + source.Name,
		"phone_id":              "explicit-" + source.PhoneID,
		"business_id":           "waba-explicit",
		"access_token":          "own-token",
		"copy_credentials_from": source.ID.String(),
	})
	testutil.SetAuthContext(req, org.ID, user.ID)

	require.NoError(t, app.CreateAccount(req))
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))

	var resp struct {
		Data handlers.AccountResponse `json:"data"`
	}
	require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &resp))
	var created models.WhatsAppAccount
	require.NoError(t, app.DB.First(&created, "id = ?", resp.Data.ID).Error)
	created.DecryptSecrets(app.Config.App.EncryptionKey)
	assert.Equal(t, "own-token", created.AccessToken)
}

func TestApp_CreateAccount_CopyCredentialsFrom_OtherOrgRejected(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	other := testutil.CreateTestOrganization(t, app.DB)
	user := createAdminUser(t, app, org.ID)
	foreign := testutil.CreateTestWhatsAppAccount(t, app.DB, other.ID)

	req := testutil.NewJSONRequest(t, map[string]any{
		"name":                  "steal-" + foreign.Name,
		"phone_id":              "steal-" + foreign.PhoneID,
		"business_id":           "waba-steal",
		"copy_credentials_from": foreign.ID.String(),
	})
	testutil.SetAuthContext(req, org.ID, user.ID)

	require.NoError(t, app.CreateAccount(req))
	assert.Equal(t, fasthttp.StatusNotFound, testutil.GetResponseStatusCode(req))
}

func TestApp_CreateAccount_CopyCredentialsFrom_InvalidID(t *testing.T) {
	t.Parallel()

	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	user := createAdminUser(t, app, org.ID)

	req := testutil.NewJSONRequest(t, map[string]any{
		"name":                  "bad-id",
		"phone_id":              "bad-id-phone",
		"business_id":           "waba-bad",
		"copy_credentials_from": "not-a-uuid",
	})
	testutil.SetAuthContext(req, org.ID, user.ID)

	require.NoError(t, app.CreateAccount(req))
	assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
}
