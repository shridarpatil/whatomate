package handlers_test

import (
	"encoding/json"
	"fmt"
	"strings"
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

type recipientImportResult struct {
	AddedCount      int  `json:"added_count"`
	SkippedCount    *int `json:"skipped_count"`
	TotalRecipients int  `json:"total_recipients"`
}

func newRecipientImportCampaign(t *testing.T) (*handlers.App, *models.BulkMessageCampaign) {
	t.Helper()
	app := newTestApp(t)
	org := testutil.CreateTestOrganization(t, app.DB)
	user := createAdminUser(t, app, org.ID)
	account := testutil.CreateTestWhatsAppAccount(t, app.DB, org.ID)
	template := testutil.CreateTestTemplate(t, app.DB, org.ID, account.Name)
	return app, createTestCampaign(t, app, org.ID, template.ID, user.ID, account.Name, models.CampaignStatusDraft)
}

func recipientImportRequest(t *testing.T, campaign *models.BulkMessageCampaign, recipients []handlers.RecipientRequest) *fastglue.Request {
	t.Helper()
	req := testutil.NewJSONRequest(t, map[string]any{"recipients": recipients})
	testutil.SetAuthContext(req, campaign.OrganizationID, campaign.CreatedBy)
	testutil.SetPathParam(req, "id", campaign.ID.String())
	return req
}

func decodeRecipientImport(t *testing.T, req *fastglue.Request) recipientImportResult {
	t.Helper()
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req), string(testutil.GetResponseBody(req)))
	var resp struct {
		Data recipientImportResult `json:"data"`
	}
	require.NoError(t, json.Unmarshal(testutil.GetResponseBody(req), &resp))
	return resp.Data
}

func assertRecipientImportCounts(t *testing.T, result recipientImportResult, added, skipped, total int) {
	t.Helper()
	assert.Equal(t, added, result.AddedCount)
	if assert.NotNil(t, result.SkippedCount, "response must include skipped_count even when zero") {
		assert.Equal(t, skipped, *result.SkippedCount)
	}
	assert.Equal(t, total, result.TotalRecipients)
}

func importedRecipients(t *testing.T, app *handlers.App, campaignID uuid.UUID, phones ...string) []models.BulkMessageRecipient {
	t.Helper()
	var rows []models.BulkMessageRecipient
	require.NoError(t, app.DB.Where("campaign_id = ?", campaignID).Order("phone_number").Find(&rows).Error)
	actual := make([]string, len(rows))
	for i, row := range rows {
		actual[i] = strings.TrimPrefix(strings.TrimSpace(row.PhoneNumber), "+")
	}
	assert.ElementsMatch(t, phones, actual)
	var campaign models.BulkMessageCampaign
	require.NoError(t, app.DB.First(&campaign, "id = ?", campaignID).Error)
	assert.Equal(t, len(phones), campaign.TotalRecipients)
	return rows
}

func TestApp_ImportRecipients_DuplicatesInRequest(t *testing.T) {
	app, campaign := newRecipientImportCampaign(t)
	req := recipientImportRequest(t, campaign, []handlers.RecipientRequest{
		{PhoneNumber: "1234567890", RecipientName: "First"},
		{PhoneNumber: "1234567890", RecipientName: "Duplicate"},
	})
	require.NoError(t, app.ImportRecipients(req))
	rows := importedRecipients(t, app, campaign.ID, "1234567890")
	require.Len(t, rows, 1)
	assert.Equal(t, "First", rows[0].RecipientName)
	assert.Equal(t, models.MessageStatusPending, rows[0].Status)
	assertRecipientImportCounts(t, decodeRecipientImport(t, req), 1, 1, 1)
}

func TestApp_ImportRecipients_LargeImport(t *testing.T) {
	app, campaign := newRecipientImportCampaign(t)
	// A single INSERT for 6,000 recipients exceeds PostgreSQL's 65,535-parameter limit.
	const total = 6000
	recipients := make([]handlers.RecipientRequest, total, total+1)
	for i := range recipients {
		recipients[i].PhoneNumber = fmt.Sprintf("1555%07d", i)
	}
	recipients = append(recipients, recipients[0])
	req := recipientImportRequest(t, campaign, recipients)
	require.NoError(t, app.ImportRecipients(req))
	assertRecipientImportCounts(t, decodeRecipientImport(t, req), total, 1, total)

	var phones []string
	require.NoError(t, app.DB.Model(&models.BulkMessageRecipient{}).
		Where("campaign_id = ?", campaign.ID).Order("phone_number").Pluck("phone_number", &phones).Error)
	require.Equal(t, total, len(phones))
	for i, phone := range phones {
		require.Equal(t, fmt.Sprintf("1555%07d", i), phone, "recipient %d", i)
	}
	require.NoError(t, app.DB.First(campaign, "id = ?", campaign.ID).Error)
	assert.Equal(t, total, campaign.TotalRecipients)
}

func TestApp_ImportRecipients_LaterBatchFailureRollsBack(t *testing.T) {
	app, campaign := newRecipientImportCampaign(t)
	old := createTestRecipient(t, app, campaign.ID, "1234567890", models.MessageStatusDelivered)
	require.NoError(t, app.DB.Model(campaign).Update("total_recipients", 1).Error)

	recipients := make([]handlers.RecipientRequest, 1001)
	for i := range recipients {
		recipients[i].PhoneNumber = fmt.Sprintf("1555%07d", i)
	}
	// Reject a row after the first 1,000 valid rows using the database's varchar(255) limit.
	recipients[1000].RecipientName = strings.Repeat("x", 256)
	req := recipientImportRequest(t, campaign, recipients)
	require.NoError(t, app.ImportRecipients(req))
	require.Equal(t, fasthttp.StatusInternalServerError, testutil.GetResponseStatusCode(req))
	assert.Contains(t, string(testutil.GetResponseBody(req)), "Failed to add recipients")
	var rows []models.BulkMessageRecipient
	require.NoError(t, app.DB.Where("campaign_id = ?", campaign.ID).Find(&rows).Error)
	require.Equal(t, 1, len(rows))
	assert.Equal(t, old.ID, rows[0].ID)
	assert.Equal(t, old.PhoneNumber, rows[0].PhoneNumber)
	assert.Equal(t, models.MessageStatusDelivered, rows[0].Status)
	require.NoError(t, app.DB.First(campaign, "id = ?", campaign.ID).Error)
	assert.Equal(t, 1, campaign.TotalRecipients)
}

func TestApp_ImportRecipients_RepeatedAndMixedPreserveMetadata(t *testing.T) {
	app, campaign := newRecipientImportCampaign(t)
	original := handlers.RecipientRequest{
		PhoneNumber: "+91 98765 43210", RecipientName: "Original",
		TemplateParams: map[string]any{"1": "Original body"},
		HeaderParams:   map[string]any{"1": "Original header"},
	}
	req := recipientImportRequest(t, campaign, []handlers.RecipientRequest{original})
	require.NoError(t, app.ImportRecipients(req))
	rows := importedRecipients(t, app, campaign.ID, "91 98765 43210")
	require.Len(t, rows, 1)
	assert.Equal(t, original.PhoneNumber, rows[0].PhoneNumber)
	originalID := rows[0].ID
	assertRecipientImportCounts(t, decodeRecipientImport(t, req), 1, 0, 1)
	require.NoError(t, app.DB.Model(&rows[0]).Updates(map[string]any{
		"status": models.MessageStatusDelivered, "whats_app_message_id": "existing-message",
	}).Error)

	duplicate := handlers.RecipientRequest{
		PhoneNumber: "919876543210", RecipientName: "Replacement",
		TemplateParams: map[string]any{"1": "Replacement body"},
		HeaderParams:   map[string]any{"1": "Replacement header"},
	}
	for _, mixed := range []bool{false, true} {
		batch := []handlers.RecipientRequest{duplicate}
		phones := []string{"91 98765 43210"}
		added := 0
		if mixed {
			batch = append(batch, handlers.RecipientRequest{
				PhoneNumber: "2234567890", RecipientName: "New",
				TemplateParams: map[string]any{"1": "New body"},
				HeaderParams:   map[string]any{"1": "New header"},
			})
			phones = append(phones, "2234567890")
			added = 1
		}
		req = recipientImportRequest(t, campaign, batch)
		require.NoError(t, app.ImportRecipients(req))
		rows = importedRecipients(t, app, campaign.ID, phones...)
		require.Len(t, rows, len(phones))
		// Pick rows by ID, not position: how "+91 98765 43210" sorts against
		// "2234567890" depends on the database collation (C puts "+" first,
		// en_US.UTF-8 ignores it), so the row order differs between setups.
		var kept, created []models.BulkMessageRecipient
		for _, row := range rows {
			if row.ID == originalID {
				kept = append(kept, row)
			} else {
				created = append(created, row)
			}
		}
		require.Len(t, kept, 1, "the original recipient must still exist")
		assert.Equal(t, original.PhoneNumber, kept[0].PhoneNumber)
		assert.Equal(t, "Original", kept[0].RecipientName)
		assert.Equal(t, models.JSONB{"1": "Original body"}, kept[0].TemplateParams)
		assert.Equal(t, models.JSONB{"1": "Original header"}, kept[0].HeaderParams)
		assert.Equal(t, models.MessageStatusDelivered, kept[0].Status)
		assert.Equal(t, "existing-message", kept[0].WhatsAppMessageID)
		if mixed {
			require.Len(t, created, 1)
			assert.Equal(t, "New", created[0].RecipientName)
			assert.Equal(t, models.JSONB{"1": "New body"}, created[0].TemplateParams)
			assert.Equal(t, models.JSONB{"1": "New header"}, created[0].HeaderParams)
			assert.Equal(t, models.MessageStatusPending, created[0].Status)
		}
		assertRecipientImportCounts(t, decodeRecipientImport(t, req), added, 1, len(phones))
	}
}

func TestApp_ImportRecipients_LeadingPlusEquivalence(t *testing.T) {
	for _, tc := range []struct {
		name     string
		existing string
		phones   []string
		added    int
	}{
		{"same request", "", []string{"+1234567890", "1234567890"}, 1},
		{"surrounding whitespace", "", []string{" \t+1234567890 \n", "1234567890"}, 1},
		{"legacy plus row", "+1234567890", []string{"1234567890", "+1234567890"}, 0},
		{"legacy plain row", "1234567890", []string{"+1234567890", "1234567890"}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, campaign := newRecipientImportCampaign(t)
			var oldID uuid.UUID
			if tc.existing != "" {
				old := createTestRecipient(t, app, campaign.ID, tc.existing, models.MessageStatusPending)
				oldID = old.ID
				require.NoError(t, app.DB.Model(campaign).Update("total_recipients", 1).Error)
			}
			batch := make([]handlers.RecipientRequest, len(tc.phones))
			for i, phone := range tc.phones {
				batch[i] = handlers.RecipientRequest{PhoneNumber: phone}
			}
			req := recipientImportRequest(t, campaign, batch)
			require.NoError(t, app.ImportRecipients(req))
			rows := importedRecipients(t, app, campaign.ID, "1234567890")
			require.Len(t, rows, 1)
			if tc.existing != "" {
				assert.Equal(t, oldID, rows[0].ID)
				assert.Equal(t, tc.existing, rows[0].PhoneNumber)
			}
			assertRecipientImportCounts(t, decodeRecipientImport(t, req), tc.added, len(tc.phones)-tc.added, 1)
		})
	}
}

func TestApp_ImportRecipients_PhoneWhitespaceEquivalence(t *testing.T) {
	for _, tc := range []struct {
		name     string
		existing string
		phones   []string
		want     []string
	}{
		{"spaced first", "", []string{"+91 98765 43210", "919876543210"}, []string{"+91 98765 43210"}},
		{"plain first", "", []string{"919876543210", "+91 98765 43210"}, []string{"919876543210"}},
		{"tabs and newlines", "", []string{"+91\t98765\n43210", "919876543210"}, []string{"+91\t98765\n43210"}},
		{"Unicode whitespace", "", []string{"+91\u00a098765\u200343210", "919876543210"}, []string{"+91\u00a098765\u200343210"}},
		{"existing spaced", "+91 98765 43210", []string{"919876543210"}, []string{"+91 98765 43210"}},
		{"existing plain", "919876543210", []string{"+91 98765 43210"}, []string{"919876543210"}},
		{"existing Unicode whitespace", "+91\u00a098765\u200343210", []string{"919876543210"}, []string{"+91\u00a098765\u200343210"}},
		{
			"distinct numbers and formatting", "",
			[]string{"919876543210", "919876543211", "9876543210", "00919876543210", "+91-98765-43210", "++919876543210"},
			[]string{"919876543210", "919876543211", "9876543210", "00919876543210", "+91-98765-43210", "++919876543210"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, campaign := newRecipientImportCampaign(t)
			added := len(tc.want)
			if tc.existing != "" {
				createTestRecipient(t, app, campaign.ID, tc.existing, models.MessageStatusPending)
				require.NoError(t, app.DB.Model(campaign).Update("total_recipients", 1).Error)
				added--
			}
			batch := make([]handlers.RecipientRequest, len(tc.phones))
			for i, phone := range tc.phones {
				batch[i] = handlers.RecipientRequest{PhoneNumber: phone}
			}
			for range 2 {
				req := recipientImportRequest(t, campaign, batch)
				require.NoError(t, app.ImportRecipients(req))
				assertRecipientImportCounts(t, decodeRecipientImport(t, req), added, len(batch)-added, len(tc.want))
				var phones []string
				require.NoError(t, app.DB.Model(&models.BulkMessageRecipient{}).
					Where("campaign_id = ?", campaign.ID).Pluck("phone_number", &phones).Error)
				assert.ElementsMatch(t, tc.want, phones)
				require.NoError(t, app.DB.First(campaign, "id = ?", campaign.ID).Error)
				assert.Equal(t, len(tc.want), campaign.TotalRecipients)
				added = 0
			}
		})
	}
}

func TestApp_ImportRecipients_ConcurrentImports(t *testing.T) {
	app, campaign := newRecipientImportCampaign(t)
	requests := []*fastglue.Request{
		recipientImportRequest(t, campaign, []handlers.RecipientRequest{
			{PhoneNumber: "+1234567890"}, {PhoneNumber: "2234567890"},
		}),
		recipientImportRequest(t, campaign, []handlers.RecipientRequest{
			{PhoneNumber: "1234567890"}, {PhoneNumber: "3234567890"},
		}),
	}
	start := make(chan struct{})
	done := make(chan error, len(requests))
	for _, req := range requests {
		go func(req *fastglue.Request) {
			<-start
			done <- app.ImportRecipients(req)
		}(req)
	}
	close(start)
	for range requests {
		require.NoError(t, <-done)
	}
	importedRecipients(t, app, campaign.ID, "1234567890", "2234567890", "3234567890")
	added, skipped, highestTotal := 0, 0, 0
	for _, req := range requests {
		result := decodeRecipientImport(t, req)
		require.NotNil(t, result.SkippedCount)
		assert.Equal(t, 2, result.AddedCount+*result.SkippedCount)
		assert.Contains(t, []int{2, 3}, result.TotalRecipients)
		added += result.AddedCount
		skipped += *result.SkippedCount
		highestTotal = max(highestTotal, result.TotalRecipients)
	}
	assert.Equal(t, 3, added)
	assert.Equal(t, 1, skipped)
	assert.Equal(t, 3, highestTotal)
}

func TestApp_ImportRecipients_IndependentCampaigns(t *testing.T) {
	app, first := newRecipientImportCampaign(t)
	second := createTestCampaign(t, app, first.OrganizationID, first.TemplateID, first.CreatedBy, first.WhatsAppAccount, models.CampaignStatusDraft)
	for _, campaign := range []*models.BulkMessageCampaign{first, second} {
		req := recipientImportRequest(t, campaign, []handlers.RecipientRequest{{PhoneNumber: "1234567890"}})
		require.NoError(t, app.ImportRecipients(req))
		importedRecipients(t, app, campaign.ID, "1234567890")
		assertRecipientImportCounts(t, decodeRecipientImport(t, req), 1, 0, 1)
	}
	importedRecipients(t, app, first.ID, "1234567890")
}

func TestApp_ImportRecipients_DeletedRecipientCanBeReadded(t *testing.T) {
	app, campaign := newRecipientImportCampaign(t)
	old := createTestRecipient(t, app, campaign.ID, "1234567890", models.MessageStatusPending)
	require.NoError(t, app.DB.Model(campaign).Update("total_recipients", 1).Error)
	req := testutil.NewRequest(t)
	testutil.SetAuthContext(req, campaign.OrganizationID, campaign.CreatedBy)
	testutil.SetPathParam(req, "id", campaign.ID.String())
	testutil.SetPathParam(req, "recipientId", old.ID.String())
	require.NoError(t, app.DeleteCampaignRecipient(req))
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
	importedRecipients(t, app, campaign.ID)

	req = recipientImportRequest(t, campaign, []handlers.RecipientRequest{{PhoneNumber: "+1234567890", RecipientName: "Readded"}})
	require.NoError(t, app.ImportRecipients(req))
	rows := importedRecipients(t, app, campaign.ID, "1234567890")
	require.Len(t, rows, 1)
	assert.NotEqual(t, old.ID, rows[0].ID)
	assert.Equal(t, "Readded", rows[0].RecipientName)
	require.NoError(t, app.DB.Unscoped().First(old, "id = ?", old.ID).Error)
	assert.True(t, old.DeletedAt.Valid)
	assertRecipientImportCounts(t, decodeRecipientImport(t, req), 1, 0, 1)
}

func TestApp_ImportRecipients_RejectionLeavesRecipientsUnchanged(t *testing.T) {
	for _, tc := range []struct {
		name    string
		status  models.CampaignStatus
		foreign bool
		want    int
	}{
		{"non-draft", models.CampaignStatusProcessing, false, fasthttp.StatusBadRequest},
		{"foreign organization", models.CampaignStatusDraft, true, fasthttp.StatusNotFound},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, campaign := newRecipientImportCampaign(t)
			old := createTestRecipient(t, app, campaign.ID, "1234567890", models.MessageStatusPending)
			require.NoError(t, app.DB.Model(campaign).Updates(map[string]any{"status": tc.status, "total_recipients": 1}).Error)
			req := recipientImportRequest(t, campaign, []handlers.RecipientRequest{{PhoneNumber: "2234567890"}})
			if tc.foreign {
				org := testutil.CreateTestOrganization(t, app.DB)
				user := createAdminUser(t, app, org.ID)
				testutil.SetAuthContext(req, org.ID, user.ID)
			}
			require.NoError(t, app.ImportRecipients(req))
			rows := importedRecipients(t, app, campaign.ID, "1234567890")
			require.Len(t, rows, 1)
			assert.Equal(t, old.ID, rows[0].ID)
			assert.Equal(t, tc.want, testutil.GetResponseStatusCode(req))
		})
	}
}

func TestApp_ImportRecipients_EmptyListDoesNotChangeRecipients(t *testing.T) {
	app, campaign := newRecipientImportCampaign(t)
	req := recipientImportRequest(t, campaign, []handlers.RecipientRequest{})
	require.NoError(t, app.ImportRecipients(req))
	importedRecipients(t, app, campaign.ID)
	assert.Equal(t, fasthttp.StatusBadRequest, testutil.GetResponseStatusCode(req))
}

func TestApp_ImportRecipients_PreservesLegacyDuplicates(t *testing.T) {
	app, campaign := newRecipientImportCampaign(t)
	first := createTestRecipient(t, app, campaign.ID, "+1234567890", models.MessageStatusDelivered)
	second := createTestRecipient(t, app, campaign.ID, "1234567890", models.MessageStatusPending)
	require.NoError(t, app.DB.Model(campaign).Update("total_recipients", 2).Error)

	req := recipientImportRequest(t, campaign, []handlers.RecipientRequest{{PhoneNumber: "1234567890"}})
	require.NoError(t, app.ImportRecipients(req))
	rows := importedRecipients(t, app, campaign.ID, "1234567890", "1234567890")
	require.Len(t, rows, 2)
	assert.ElementsMatch(t, []uuid.UUID{first.ID, second.ID}, []uuid.UUID{rows[0].ID, rows[1].ID})
	assertRecipientImportCounts(t, decodeRecipientImport(t, req), 0, 1, 2)
}

func TestApp_ImportRecipients_CountUpdateFailureRollsBack(t *testing.T) {
	app, campaign := newRecipientImportCampaign(t)
	constraint := "test_import_total_" + strings.ReplaceAll(campaign.ID.String(), "-", "")
	require.NoError(t, app.DB.Exec(fmt.Sprintf(
		"ALTER TABLE bulk_message_campaigns ADD CONSTRAINT %s CHECK (id <> '%s'::uuid OR total_recipients = 0)",
		constraint, campaign.ID,
	)).Error)
	t.Cleanup(func() {
		assert.NoError(t, app.DB.Exec("ALTER TABLE bulk_message_campaigns DROP CONSTRAINT "+constraint).Error)
	})

	req := recipientImportRequest(t, campaign, []handlers.RecipientRequest{{PhoneNumber: "1234567890"}})
	require.NoError(t, app.ImportRecipients(req))
	assert.Equal(t, fasthttp.StatusInternalServerError, testutil.GetResponseStatusCode(req))
	importedRecipients(t, app, campaign.ID)
}

func TestApp_ImportRecipients_QueuesEachNumberOnce(t *testing.T) {
	app, campaign := newRecipientImportCampaign(t)
	mockQueue := testutil.NewMockQueue()
	app.Queue = mockQueue
	for range 2 {
		req := recipientImportRequest(t, campaign, []handlers.RecipientRequest{{PhoneNumber: "+1234567890"}})
		require.NoError(t, app.ImportRecipients(req))
		require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
	}
	rows := importedRecipients(t, app, campaign.ID, "1234567890")

	req := testutil.NewJSONRequest(t, nil)
	testutil.SetAuthContext(req, campaign.OrganizationID, campaign.CreatedBy)
	testutil.SetPathParam(req, "id", campaign.ID.String())
	require.NoError(t, app.StartCampaign(req))
	require.Equal(t, fasthttp.StatusOK, testutil.GetResponseStatusCode(req))
	require.Len(t, mockQueue.Jobs, 1)
	assert.Equal(t, rows[0].ID, mockQueue.Jobs[0].RecipientID)
}
