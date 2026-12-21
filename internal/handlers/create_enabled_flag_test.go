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
	"github.com/zerodha/fastglue"
)

// The enabled / is_active columns on these models are tagged
// `gorm:"default:true"`. GORM replaces a zero-value field that has a default
// with that default on INSERT, so a create handler that passes the request's
// false straight to Create stores true. These tests pin the contract for every
// create handler with such a flag: an explicit false is stored as false, and an
// omitted flag keeps the default of true.
func TestApp_Create_HonoursDisabledFlag(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name    string
		flag    string
		body    map[string]any
		create  func(app *handlers.App, r *fastglue.Request) error
		enabled func(t *testing.T, app *handlers.App, id uuid.UUID) bool
	}{
		{
			name: "keyword rule",
			flag: "enabled",
			body: map[string]any{
				"name":             "Flag Rule",
				"keywords":         []string{"flagrule"},
				"response_content": map[string]any{"text": "hi"},
			},
			create: func(app *handlers.App, r *fastglue.Request) error { return app.CreateKeywordRule(r) },
			enabled: func(t *testing.T, app *handlers.App, id uuid.UUID) bool {
				var m models.KeywordRule
				require.NoError(t, app.DB.First(&m, "id = ?", id).Error)
				return m.IsEnabled
			},
		},
		{
			name: "ai context",
			flag: "enabled",
			body: map[string]any{
				"name":           "Flag Context",
				"context_type":   "static",
				"static_content": "some context",
			},
			create: func(app *handlers.App, r *fastglue.Request) error { return app.CreateAIContext(r) },
			enabled: func(t *testing.T, app *handlers.App, id uuid.UUID) bool {
				var m models.AIContext
				require.NoError(t, app.DB.First(&m, "id = ?", id).Error)
				return m.IsEnabled
			},
		},
		{
			name: "custom action",
			flag: "is_active",
			body: map[string]any{
				"name":        "Flag Action",
				"action_type": "webhook",
				"config":      map[string]any{"url": "https://example.com/hook", "method": "POST"},
			},
			create: func(app *handlers.App, r *fastglue.Request) error { return app.CreateCustomAction(r) },
			enabled: func(t *testing.T, app *handlers.App, id uuid.UUID) bool {
				var m models.CustomAction
				require.NoError(t, app.DB.First(&m, "id = ?", id).Error)
				return m.IsActive
			},
		},
		{
			name: "ivr flow",
			flag: "is_active",
			body: map[string]any{
				"name":             "Flag IVR",
				"whatsapp_account": "flag-account",
			},
			create: func(app *handlers.App, r *fastglue.Request) error { return app.CreateIVRFlow(r) },
			enabled: func(t *testing.T, app *handlers.App, id uuid.UUID) bool {
				var m models.IVRFlow
				require.NoError(t, app.DB.First(&m, "id = ?", id).Error)
				return m.IsActive
			},
		},
	}

	for _, tc := range cases {
		for _, variant := range []struct {
			name string
			set  bool // whether to send the flag at all
			want bool
		}{
			{name: "explicit false is stored as false", set: true, want: false},
			{name: "omitted defaults to true", set: false, want: true},
		} {
			t.Run(tc.name+"/"+variant.name, func(t *testing.T) {
				app := newTestApp(t)
				org := testutil.CreateTestOrganization(t, app.DB)
				user := createAdminUser(t, app, org.ID)

				body := map[string]any{}
				for k, v := range tc.body {
					body[k] = v
				}
				if variant.set {
					body[tc.flag] = false
				}

				req := testutil.NewJSONRequest(t, body)
				testutil.SetAuthContext(req, org.ID, user.ID)

				require.NoError(t, tc.create(app, req))
				require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req),
					"body: %s", testutil.GetResponseBody(req))

				var resp struct {
					Data struct {
						ID string `json:"id"`
					} `json:"data"`
				}
				require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &resp))
				id, err := uuid.Parse(resp.Data.ID)
				require.NoError(t, err)

				assert.Equal(t, variant.want, tc.enabled(t, app, id))
			})
		}
	}
}
