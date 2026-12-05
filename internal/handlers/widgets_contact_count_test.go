package handlers_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/handlers"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/shridarpatil/whatomate/test/testutil"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/valyala/fasthttp"
	"gorm.io/gorm"
)

func contactCountTestApp(t *testing.T) (*handlers.App, uuid.UUID, uuid.UUID) {
	t.Helper()
	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	role := testutil.CreateTestRoleExact(t, app.DB, org.ID, "Contact counts", false, false, getAnalyticsPermissions(t, app))
	user := testutil.CreateTestUser(t, app.DB, org.ID, testutil.WithRoleID(&role.ID))
	return app, org.ID, user.ID
}

func TestApp_CreateWidget_ContactCountMode(t *testing.T) {
	app, orgID, userID := contactCountTestApp(t)
	for _, tc := range []struct {
		name    string
		source  string
		metric  string
		display string
		config  map[string]any
		invalid bool
	}{
		{name: "legacy", source: "contacts", metric: "count"},
		{name: "activity", source: "contacts", metric: "count", config: map[string]any{"count_mode": "activity"}},
		{name: "current default display", source: "contacts", metric: "count", config: map[string]any{"count_mode": "current_total", "custom": "retained"}},
		{name: "current", source: "contacts", metric: "count", display: "number", config: map[string]any{"count_mode": "current_total"}},
		{name: "unknown", source: "contacts", metric: "count", config: map[string]any{"count_mode": "all"}, invalid: true},
		{name: "empty", source: "contacts", metric: "count", config: map[string]any{"count_mode": ""}, invalid: true},
		{name: "null", source: "contacts", metric: "count", config: map[string]any{"count_mode": nil}, invalid: true},
		{name: "boolean", source: "contacts", metric: "count", config: map[string]any{"count_mode": true}, invalid: true},
		{name: "object", source: "contacts", metric: "count", config: map[string]any{"count_mode": map[string]any{}}, invalid: true},
		{name: "messages", source: "messages", metric: "count", config: map[string]any{"count_mode": "current_total"}, invalid: true},
		{name: "sum", source: "contacts", metric: "sum", config: map[string]any{"count_mode": "current_total"}, invalid: true},
		{name: "average", source: "contacts", metric: "avg", config: map[string]any{"count_mode": "current_total"}, invalid: true},
		{name: "chart", source: "contacts", metric: "count", display: "chart", config: map[string]any{"count_mode": "current_total"}, invalid: true},
		{name: "table", source: "contacts", metric: "count", display: "table", config: map[string]any{"count_mode": "current_total"}, invalid: true},
		{name: "percentage", source: "contacts", metric: "count", display: "percentage", config: map[string]any{"count_mode": "current_total"}, invalid: true},
		{name: "shortcuts", display: "shortcuts", config: map[string]any{"count_mode": "current_total"}, invalid: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := testutil.NewJSONRequest(t, map[string]any{
				"name": tc.name, "data_source": tc.source, "metric": tc.metric,
				"display_type": tc.display, "config": tc.config,
			})
			testutil.SetAuthContext(req, orgID, userID)
			require.NoError(t, app.CreateWidget(req))
			if tc.invalid {
				assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
				return
			}
			require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))
			var response struct {
				Data handlers.WidgetResponse `json:"data"`
			}
			require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &response))
			var stored models.Widget
			require.NoError(t, app.DB.First(&stored, "id = ?", response.Data.ID).Error)
			assert.Equal(t, tc.config["count_mode"], stored.Config["count_mode"])
			assert.Equal(t, tc.config["custom"], stored.Config["custom"])
			assert.Equal(t, stored.Config["count_mode"], response.Data.Config["count_mode"])
		})
	}
}

func TestApp_UpdateWidget_ContactCountMode(t *testing.T) {
	app, orgID, userID := contactCountTestApp(t)
	for _, tc := range []struct {
		name    string
		mode    string
		source  string
		update  map[string]any
		invalid bool
	}{
		{name: "mode only", source: "contacts", update: map[string]any{"config": map[string]any{"count_mode": "current_total", "custom": "retained"}}},
		{name: "name only retains mode", source: "contacts", mode: "current_total", update: map[string]any{"name": "Renamed"}},
		{name: "explicit activity", source: "contacts", mode: "current_total", update: map[string]any{"config": map[string]any{"count_mode": "activity", "custom": "retained"}}},
		{name: "clear mode and change source", source: "contacts", mode: "current_total", update: map[string]any{"data_source": "messages", "config": map[string]any{"custom": "retained"}}},
		{name: "source only incompatible", source: "contacts", mode: "current_total", update: map[string]any{"data_source": "messages"}, invalid: true},
		{name: "metric only incompatible", source: "contacts", mode: "current_total", update: map[string]any{"metric": "sum"}, invalid: true},
		{name: "display only incompatible", source: "contacts", mode: "current_total", update: map[string]any{"display_type": "chart"}, invalid: true},
		{name: "static display incompatible", source: "contacts", mode: "current_total", update: map[string]any{"display_type": "shortcuts"}, invalid: true},
		{name: "mode only incompatible", source: "messages", update: map[string]any{"config": map[string]any{"count_mode": "current_total"}}, invalid: true},
		{name: "invalid mode", source: "contacts", update: map[string]any{"config": map[string]any{"count_mode": "invalid"}}, invalid: true},
		{name: "combined compatible", source: "messages", update: map[string]any{"data_source": "contacts", "config": map[string]any{"count_mode": "current_total", "custom": "retained"}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			widget := createTestWidget(t, app, orgID, &userID, tc.name, false, false)
			widget.DataSource = tc.source
			widget.Config = models.JSONB{"custom": "retained"}
			if tc.mode != "" {
				widget.Config["count_mode"] = tc.mode
			}
			require.NoError(t, app.DB.Save(widget).Error)
			req := testutil.NewJSONRequest(t, tc.update)
			testutil.SetAuthContext(req, orgID, userID)
			testutil.SetPathParam(req, "id", widget.ID.String())
			require.NoError(t, app.UpdateWidget(req))
			var stored models.Widget
			require.NoError(t, app.DB.First(&stored, "id = ?", widget.ID).Error)
			if tc.invalid {
				assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
				assert.Equal(t, widget.Config, stored.Config)
				assert.Equal(t, widget.DataSource, stored.DataSource)
				assert.Equal(t, widget.Metric, stored.Metric)
				assert.Equal(t, widget.DisplayType, stored.DisplayType)
				return
			}
			require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))
			expectedMode := any(nil)
			if tc.mode != "" {
				expectedMode = tc.mode
			}
			if config, ok := tc.update["config"].(map[string]any); ok {
				expectedMode = config["count_mode"]
			}
			assert.Equal(t, expectedMode, stored.Config["count_mode"])
			assert.Equal(t, "retained", stored.Config["custom"])
			getReq := testutil.NewGETRequest(t)
			testutil.SetAuthContext(getReq, orgID, userID)
			testutil.SetPathParam(getReq, "id", widget.ID.String())
			require.NoError(t, app.GetWidget(getReq))
			var response struct {
				Data handlers.WidgetResponse `json:"data"`
			}
			require.NoError(t, json.Unmarshal(testutil.GetResponseBody(getReq), &response))
			assert.Equal(t, expectedMode, response.Data.Config["count_mode"])
		})
	}
}

func TestApp_WidgetMarketingOptOutValidationAndMetadata(t *testing.T) {
	app, orgID, userID := contactCountTestApp(t)
	req := testutil.NewGETRequest(t)
	testutil.SetAuthContext(req, orgID, userID)
	require.NoError(t, app.GetWidgetDataSources(req))
	var sources struct {
		Data struct {
			Sources []struct {
				Name   string   `json:"name"`
				Fields []string `json:"fields"`
			} `json:"data_sources"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &sources))
	found := false
	for _, source := range sources.Data.Sources {
		if source.Name == "contacts" {
			assert.Contains(t, source.Fields, "marketing_opt_out")
			found = true
		}
	}
	require.True(t, found)

	widget := createTestWidget(t, app, orgID, &userID, "Boolean validation", false, false)
	widget.DataSource = "contacts"
	require.NoError(t, app.DB.Save(widget).Error)
	for _, tc := range []struct {
		operator string
		value    string
		valid    bool
	}{
		{"equals", "true", true}, {"equals", "false", true},
		{"not_equals", "true", true}, {"not_equals", "false", true},
		{"contains", "true", false}, {"gt", "false", false},
		{"", "true", false}, {"equals", "yes", false},
		{"equals", "1", false}, {"equals", "", false},
		{"equals", "TRUE", false}, {"equals", "false OR true", false},
	} {
		t.Run(tc.operator+"/"+tc.value, func(t *testing.T) {
			body := map[string]any{
				"name": "Boolean validation", "data_source": "contacts", "metric": "count",
				"filters": []handlers.FilterInput{{Field: "marketing_opt_out", Operator: tc.operator, Value: tc.value}},
			}
			for _, update := range []bool{false, true} {
				req := testutil.NewJSONRequest(t, body)
				testutil.SetAuthContext(req, orgID, userID)
				if update {
					testutil.SetPathParam(req, "id", widget.ID.String())
					require.NoError(t, app.UpdateWidget(req))
				} else {
					require.NoError(t, app.CreateWidget(req))
				}
				status := fasthttp.StatusBadRequest
				if tc.valid {
					status = fasthttp.StatusOK
				}
				assert.Equal(t, status, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))
			}
		})
	}
}

func TestApp_WidgetContactCounts(t *testing.T) {
	app, orgID, userID := contactCountTestApp(t)
	otherOrg := testutil.CreateTestOrganization(t, app.DB)
	recent := time.Date(2026, 5, 10, 12, 0, 0, 0, time.UTC)
	previous := time.Date(2026, 5, 8, 12, 0, 0, 0, time.UTC)
	old := time.Date(2020, 1, 1, 12, 0, 0, 0, time.UTC)
	for _, seed := range []struct {
		orgID  uuid.UUID
		optOut bool
		last   *time.Time
	}{
		{orgID, true, &recent}, {orgID, true, &recent},
		{orgID, true, &previous}, {orgID, true, &old}, {orgID, true, nil},
		{orgID, false, &recent}, {orgID, false, &previous}, {orgID, false, nil},
		{otherOrg.ID, true, &recent}, {otherOrg.ID, false, nil},
	} {
		testutil.CreateTestContactWith(t, app.DB, seed.orgID, func(contact *models.Contact) {
			contact.PhoneNumber = uuid.NewString()
			contact.MarketingOptOut = seed.optOut
			contact.LastMessageAt = seed.last
			if seed.orgID == orgID {
				contact.AssignedUserID = &userID
			}
		})
	}

	for _, tc := range []struct {
		name     string
		mode     string
		operator string
		value    string
		assignee string
		total    float64
		prev     float64
		change   float64
	}{
		{name: "all current", mode: "current_total", total: 8},
		{name: "opted out", mode: "current_total", operator: "equals", value: "true", total: 5},
		{name: "not opted out", mode: "current_total", operator: "equals", value: "false", total: 3},
		{name: "not true", mode: "current_total", operator: "not_equals", value: "true", total: 3},
		{name: "not false", mode: "current_total", operator: "not_equals", value: "false", total: 5},
		{name: "multiple filters", mode: "current_total", operator: "equals", value: "true", assignee: userID.String(), total: 5},
		{name: "zero", mode: "current_total", operator: "equals", value: "true", assignee: uuid.NewString(), total: 0},
		{name: "legacy activity", operator: "equals", value: "true", total: 2, prev: 1, change: 100},
		{name: "explicit activity", mode: "activity", operator: "equals", value: "true", total: 2, prev: 1, change: 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			widget := createTestWidget(t, app, orgID, &userID, tc.name, false, false)
			widget.DataSource = "contacts"
			widget.Config = models.JSONB{}
			if tc.mode != "" {
				widget.Config["count_mode"] = tc.mode
			}
			if tc.operator != "" {
				widget.Filters = models.JSONBArray{map[string]any{"field": "marketing_opt_out", "operator": tc.operator, "value": tc.value}}
			}
			if tc.assignee != "" {
				widget.Filters = append(widget.Filters, map[string]any{"field": "assigned_user_id", "operator": "equals", "value": tc.assignee})
			}
			require.NoError(t, app.DB.Save(widget).Error)
			for _, dates := range []string{"?from=2026-05-10&to=2026-05-11", "?from=1990-01-01&to=1990-01-02"} {
				if dates != "?from=2026-05-10&to=2026-05-11" && tc.mode != "current_total" {
					continue
				}
				req := testutil.NewGETRequest(t)
				req.RequestCtx.Request.SetRequestURI("/api/widgets/" + widget.ID.String() + "/data" + dates)
				testutil.SetAuthContext(req, orgID, userID)
				testutil.SetPathParam(req, "id", widget.ID.String())
				require.NoError(t, app.GetWidgetData(req))
				require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))
				var response struct {
					Data handlers.WidgetDataResponse `json:"data"`
				}
				require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &response))
				assert.Equal(t, tc.total, response.Data.Value)
				assert.Equal(t, tc.prev, response.Data.PrevValue)
				assert.Equal(t, tc.change, response.Data.Change)

				bulk := testutil.NewGETRequest(t)
				bulk.RequestCtx.Request.SetRequestURI("/api/widgets/data" + dates)
				testutil.SetAuthContext(bulk, orgID, userID)
				require.NoError(t, app.GetAllWidgetsData(bulk))
				var all struct {
					Data struct {
						Data map[string]handlers.WidgetDataResponse `json:"data"`
					} `json:"data"`
				}
				require.NoError(t, json.Unmarshal(testutil.GetResponseBody(bulk), &all))
				assert.Equal(t, response.Data, all.Data.Data[widget.ID.String()])
			}
		})
	}

	for _, display := range []string{"chart", "table"} {
		t.Run(display+" boolean grouping", func(t *testing.T) {
			widget := createTestWidget(t, app, orgID, &userID, display, false, false)
			widget.DataSource = "contacts"
			widget.DisplayType = display
			widget.ChartType = "pie"
			widget.GroupByField = "marketing_opt_out"
			require.NoError(t, app.DB.Save(widget).Error)
			req := testutil.NewGETRequest(t)
			req.RequestCtx.Request.SetRequestURI("/?from=2026-05-10&to=2026-05-11")
			testutil.SetAuthContext(req, orgID, userID)
			testutil.SetPathParam(req, "id", widget.ID.String())
			require.NoError(t, app.GetWidgetData(req))
			var response struct {
				Data handlers.WidgetDataResponse `json:"data"`
			}
			require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &response))
			assert.ElementsMatch(t, []handlers.DataPoint{{Label: "true", Value: 2}, {Label: "false", Value: 1}}, response.Data.DataPoints)
		})
	}
}

func TestApp_WidgetCurrentTotal_QueryError(t *testing.T) {
	app, orgID, userID := contactCountTestApp(t)
	widget := createTestWidget(t, app, orgID, &userID, "Current total error", false, false)
	widget.DataSource = "contacts"
	widget.Config = models.JSONB{"count_mode": "current_total"}
	require.NoError(t, app.DB.Save(widget).Error)
	require.NoError(t, app.DB.Callback().Query().Before("gorm:query").Register("test:contact_count_error", func(db *gorm.DB) {
		if db.Statement.Table == "contacts" {
			db.AddError(errors.New("contact count unavailable"))
		}
	}))
	t.Cleanup(func() { app.DB.Callback().Query().Remove("test:contact_count_error") })

	req := testutil.NewGETRequest(t)
	testutil.SetAuthContext(req, orgID, userID)
	testutil.SetPathParam(req, "id", widget.ID.String())
	require.NoError(t, app.GetWidgetData(req))
	assert.Equal(t, fasthttp.StatusInternalServerError, testutil.GetResponseStatusCode(req))

	bulk := testutil.NewGETRequest(t)
	testutil.SetAuthContext(bulk, orgID, userID)
	require.NoError(t, app.GetAllWidgetsData(bulk))
	var all struct {
		Data struct {
			Data map[string]handlers.WidgetDataResponse `json:"data"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(testutil.GetResponseBody(bulk), &all))
	assert.NotContains(t, all.Data.Data, widget.ID.String(), "failed counts must not appear as successful zeroes")
}
