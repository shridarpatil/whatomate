package handlers

import (
	"strings"
	"time"

	"github.com/shridarpatil/whatomate/internal/models"
)

// processTemplateCategoryUpdate records a Meta "template_category_update" webhook.
//
// Meta sends two shapes:
//   - advance notice: correct_category is the category the template is about to move to
//     (new_category is then the current one) and category_update_timestamp says when;
//   - completed change: previous_category and new_category.
func (a *App) processTemplateCategoryUpdate(wabaID, templateName, templateLanguage, previous, current, upcoming string, timestamp int64) {
	previous, current, upcoming = strings.ToUpper(previous), strings.ToUpper(current), strings.ToUpper(upcoming)
	if templateName == "" || (current == "" && upcoming == "") {
		a.Log.Warn("Template category update missing template name or category", "waba_id", wabaID)
		return
	}

	var at *time.Time
	if timestamp > 0 {
		t := time.Unix(timestamp, 0).UTC()
		at = &t
	}

	var updates map[string]any
	if upcoming != "" {
		updates = map[string]any{"pending_category": upcoming, "pending_category_at": at}
	} else {
		if at == nil {
			now := time.Now().UTC()
			at = &now
		}
		updates = map[string]any{
			"category":            current,
			"category_changed_at": at,
			"pending_category":    "",
			"pending_category_at": nil,
		}
		// A redelivered webhook may omit previous_category; keep what is already stored.
		if previous != "" && previous != current {
			updates["previous_category"] = previous
		}
	}

	var accounts []models.WhatsAppAccount
	if err := a.DB.Where("business_id = ?", wabaID).Find(&accounts).Error; err != nil {
		a.Log.Error("Failed to find WhatsApp accounts for WABA", "error", err, "waba_id", wabaID)
		return
	}
	if len(accounts) == 0 {
		a.Log.Warn("No WhatsApp accounts found for WABA", "waba_id", wabaID)
		return
	}

	for _, account := range accounts {
		result := a.DB.Model(&models.Template{}).
			Where("organization_id = ? AND whats_app_account = ? AND name = ? AND language = ?",
				account.OrganizationID, account.Name, templateName, templateLanguage).
			Updates(updates)
		if result.Error != nil {
			a.Log.Error("Failed to update template category", "error", result.Error,
				"account", account.Name, "template", templateName, "language", templateLanguage)
			continue
		}
		if result.RowsAffected > 0 {
			a.Log.Warn("Meta template category update", "account", account.Name,
				"template", templateName, "language", templateLanguage,
				"previous", previous, "current", current, "upcoming", upcoming)
		}
	}
}

// categorySyncUpdates returns the extra columns to write when "Sync from Meta" finds a
// different category from the stored one, so changes missed by the webhook still show.
func categorySyncUpdates(existing models.Template, metaCategory string) map[string]any {
	if existing.MetaTemplateID == "" || existing.Category == "" || metaCategory == "" ||
		strings.EqualFold(existing.Category, metaCategory) {
		return nil
	}
	return map[string]any{
		"previous_category":   strings.ToUpper(existing.Category),
		"category_changed_at": time.Now().UTC(),
		"pending_category":    "",
		"pending_category_at": nil,
	}
}
