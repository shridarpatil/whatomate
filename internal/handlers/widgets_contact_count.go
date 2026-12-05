package handlers

import (
	"errors"

	"github.com/shridarpatil/whatomate/internal/models"
)

func validateWidgetContactCount(widget models.Widget) error {
	if mode, exists := widget.Config["count_mode"]; exists {
		switch mode {
		case "activity":
		case "current_total":
			if widget.DataSource != "contacts" || widget.Metric != "count" || widget.DisplayType != "number" {
				return errors.New("Current total requires contacts, count metric and number display")
			}
		default:
			return errors.New("Invalid count mode")
		}
	}

	if widget.DataSource == "contacts" {
		for _, value := range widget.Filters {
			filter, ok := value.(map[string]any)
			if !ok || widgetGetString(filter, "field") != "marketing_opt_out" {
				continue
			}
			operator := widgetGetString(filter, "operator")
			if operator != "equals" && operator != "not_equals" {
				return errors.New("Marketing opt out only supports equals and not_equals")
			}
			value := widgetGetString(filter, "value")
			if value != "true" && value != "false" {
				return errors.New("Marketing opt out value must be true or false")
			}
		}
	}
	return nil
}
