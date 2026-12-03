package handlers

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shridarpatil/whatomate/internal/models"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestProcessTemplateCategoryUpdate(t *testing.T) {
	app := webhookTestApp(t)
	uid := uuid.New().String()[:8]
	org := models.Organization{BaseModel: models.BaseModel{ID: uuid.New()}, Name: "cat-" + uid, Slug: "cat-" + uid}
	require.NoError(t, app.DB.Create(&org).Error)
	account := models.WhatsAppAccount{
		BaseModel: models.BaseModel{ID: uuid.New()}, OrganizationID: org.ID, Name: "cat-acct-" + uid,
		PhoneID: "phone-" + uid, BusinessID: "biz-" + uid, AccessToken: "token",
	}
	require.NoError(t, app.DB.Create(&account).Error)
	tpl := models.Template{
		BaseModel: models.BaseModel{ID: uuid.New()}, OrganizationID: org.ID, WhatsAppAccount: account.Name,
		Name: "welcome_" + uid, Language: "en", Category: "UTILITY", BodyContent: "Hi",
	}
	require.NoError(t, app.DB.Create(&tpl).Error)
	reload := func() models.Template {
		var got models.Template
		require.NoError(t, app.DB.First(&got, "id = ?", tpl.ID).Error)
		return got
	}

	// Advance notice: category stays, the upcoming one is recorded.
	when := time.Now().Add(24 * time.Hour).Unix()
	app.processTemplateCategoryUpdate(account.BusinessID, tpl.Name, "en", "", "UTILITY", "MARKETING", when)
	got := reload()
	assert.Equal(t, "UTILITY", got.Category)
	assert.Equal(t, "MARKETING", got.PendingCategory)
	require.NotNil(t, got.PendingCategoryAt)
	assert.Equal(t, when, got.PendingCategoryAt.Unix())

	// Completed change: category moves, previous is kept, pending is cleared.
	app.processTemplateCategoryUpdate(account.BusinessID, tpl.Name, "en", "UTILITY", "MARKETING", "", 0)
	got = reload()
	assert.Equal(t, "MARKETING", got.Category)
	assert.Equal(t, "UTILITY", got.PreviousCategory)
	assert.Empty(t, got.PendingCategory)
	assert.Nil(t, got.PendingCategoryAt)
	assert.NotNil(t, got.CategoryChangedAt)

	// A different WABA or language changes nothing.
	app.processTemplateCategoryUpdate("other-waba", tpl.Name, "en", "MARKETING", "UTILITY", "", 0)
	app.processTemplateCategoryUpdate(account.BusinessID, tpl.Name, "hi", "MARKETING", "UTILITY", "", 0)
	assert.Equal(t, "MARKETING", reload().Category)
}

func TestCategorySyncUpdates(t *testing.T) {
	t.Parallel()
	onMeta := models.Template{MetaTemplateID: "1", Category: "UTILITY"}
	assert.Equal(t, "UTILITY", categorySyncUpdates(onMeta, "MARKETING")["previous_category"])
	assert.Nil(t, categorySyncUpdates(onMeta, "UTILITY"))
	assert.Nil(t, categorySyncUpdates(models.Template{Category: "UTILITY"}, "MARKETING"), "local draft")
}
