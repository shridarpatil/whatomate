package templateutil

import (
	"fmt"
	"regexp"
	"strings"
)

// ParameterPattern matches template parameters like {{1}}, {{name}}, {{order_id}}
var ParameterPattern = regexp.MustCompile(`\{\{([^}]+)\}\}`)

// isPositionalParam returns true if the parameter name is purely numeric (e.g. "1", "2").
func isPositionalParam(name string) bool {
	for _, c := range name {
		if c < '0' || c > '9' {
			return false
		}
	}
	return len(name) > 0
}

// ValidateHeaderParamCount enforces Meta's restriction that a TEXT header may
// contain at most one variable ({{...}}); duplicate references to the same
// variable name still count as one. Callers should only invoke this for
// HeaderType == "TEXT".
func ValidateHeaderParamCount(content string) error {
	names := ExtParamNames(content)
	if len(names) > 1 {
		return fmt.Errorf("header text may contain at most one variable; found %d", len(names))
	}
	return nil
}

// ValidateNoMixedParams checks that content does not mix positional ({{1}}) and
// named ({{name}}) parameters. Returns an error if both types are present.
func ValidateNoMixedParams(content string) error {
	names := ExtParamNames(content)
	if len(names) == 0 {
		return nil
	}

	hasPositional := false
	hasNamed := false
	for _, n := range names {
		if isPositionalParam(n) {
			hasPositional = true
		} else {
			hasNamed = true
		}
		if hasPositional && hasNamed {
			return fmt.Errorf("template cannot mix positional ({{1}}, {{2}}) and named ({{name}}) parameters")
		}
	}
	return nil
}

// ExtParamNames extracts parameter names from template content.
// Supports both positional ({{1}}, {{2}}) and named ({{name}}, {{order_id}}) parameters.
// Returns parameter names in order of first occurrence, without duplicates.
func ExtParamNames(content string) []string {
	matches := ParameterPattern.FindAllStringSubmatch(content, -1)
	if len(matches) == 0 {
		return nil
	}

	seen := make(map[string]bool)
	var names []string
	for _, match := range matches {
		if len(match) > 1 {
			name := strings.TrimSpace(match[1])
			if name != "" && !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	return names
}

// ResolveParamsFromMap resolves both positional and named parameters to ordered values
// using a map[string]string parameter source.
func ResolveParamsFromMap(paramNames []string, params map[string]string) []string {
	if len(paramNames) == 0 || len(params) == 0 {
		return nil
	}

	result := make([]string, len(paramNames))
	for i, name := range paramNames {
		// Try named key first
		if val, ok := params[name]; ok {
			result[i] = val
			continue
		}
		// Fall back to positional key (1-indexed)
		key := fmt.Sprintf("%d", i+1)
		if val, ok := params[key]; ok {
			result[i] = val
			continue
		}
		// Default to empty string
		result[i] = ""
	}
	return result
}

// ResolveParams resolves both positional and named parameters to ordered values
// using a map[string]any parameter source (e.g. models.JSONB).
func ResolveParams(bodyContent string, params map[string]any) []string {
	if len(params) == 0 {
		return nil
	}

	paramNames := ExtParamNames(bodyContent)
	if len(paramNames) == 0 {
		return nil
	}

	result := make([]string, len(paramNames))
	for i, name := range paramNames {
		// Try named key first
		if val, ok := params[name]; ok {
			result[i] = fmt.Sprintf("%v", val)
			continue
		}
		// Fall back to positional key (1-indexed)
		key := fmt.Sprintf("%d", i+1)
		if val, ok := params[key]; ok {
			result[i] = fmt.Sprintf("%v", val)
			continue
		}
		// Default to empty string
		result[i] = ""
	}
	return result
}

// ReplaceWithStringParams replaces {{1}}, {{2}}, {{name}}, etc. placeholders with actual values
// from a map[string]string.
func ReplaceWithStringParams(content string, params map[string]string) string {
	if content == "" || len(params) == 0 {
		return content
	}

	result := content
	paramNames := ExtParamNames(content)
	for i, name := range paramNames {
		// Try to get value by name first (works for both named and positional)
		if val, ok := params[name]; ok {
			result = strings.ReplaceAll(result, fmt.Sprintf("{{%s}}", name), val)
			continue
		}
		// Fall back to positional key (1-indexed)
		key := fmt.Sprintf("%d", i+1)
		if val, ok := params[key]; ok {
			result = strings.ReplaceAll(result, fmt.Sprintf("{{%s}}", name), val)
		}
	}
	return result
}

// ReplaceWithJSONBParams replaces both positional ({{1}}) and named ({{name}}) placeholders
// using a map[string]any parameter source. bodyContent is used to extract parameter
// names (typically the template's body content), and content is the string to perform
// replacements on.
func ReplaceWithJSONBParams(bodyContent, content string, params map[string]any) string {
	if len(params) == 0 {
		return content
	}

	paramNames := ExtParamNames(bodyContent)
	if len(paramNames) == 0 {
		return content
	}

	for i, name := range paramNames {
		// Try named key first
		var val string
		if v, ok := params[name]; ok {
			val = fmt.Sprintf("%v", v)
		} else if v, ok := params[fmt.Sprintf("%d", i+1)]; ok {
			// Fall back to positional key
			val = fmt.Sprintf("%v", v)
		}

		// Replace both named and positional placeholders
		content = strings.ReplaceAll(content, fmt.Sprintf("{{%s}}", name), val)
		content = strings.ReplaceAll(content, fmt.Sprintf("{{%d}}", i+1), val)
	}
	return content
}

// HeaderText returns a template's TEXT header with its variable filled in, for
// showing the header in the chat bubble. A value in params wins; fallback (the
// body params) is consulted for the same name, matching how the header is sent.
// Returns "" for media and empty headers.
func HeaderText(headerType, headerContent string, params, fallback map[string]string) string {
	if !strings.EqualFold(headerType, "TEXT") || headerContent == "" {
		return ""
	}
	return ParameterPattern.ReplaceAllStringFunc(headerContent, func(m string) string {
		name := strings.TrimSpace(m[2 : len(m)-2])
		if v := params[name]; v != "" {
			return v
		}
		if v := fallback[name]; v != "" {
			return v
		}
		return m
	})
}

// ResolveButtons copies a template's buttons for storing on a sent message,
// filling the dynamic part of URL buttons from urlParams (keyed by button
// index, as sent to Meta). A URL that still has a variable is dropped, so the
// chat doesn't link to a broken address.
func ResolveButtons(buttons []any, urlParams map[string]string) []any {
	out := make([]any, len(buttons))
	for i, btn := range buttons {
		btnMap, ok := btn.(map[string]any)
		if !ok {
			out[i] = btn
			continue
		}
		resolved := make(map[string]any, len(btnMap))
		for k, v := range btnMap {
			resolved[k] = v
		}
		if resolved["type"] == "URL" {
			if urlStr, ok := resolved["url"].(string); ok {
				if val, exists := urlParams[fmt.Sprintf("%d", i)]; exists {
					// Literal, so a "$" in the value isn't read as a group reference.
					urlStr = ParameterPattern.ReplaceAllLiteralString(urlStr, val)
				}
				if ParameterPattern.MatchString(urlStr) {
					delete(resolved, "url")
				} else {
					resolved["url"] = urlStr
				}
			}
		}
		out[i] = resolved
	}
	return out
}

// TemplateMessageData builds the interactive_data stored on a sent template
// message so the chat bubble can show what the recipient sees: the resolved
// TEXT header and the buttons. Returns nil when there is neither.
func TemplateMessageData(headerText string, buttons []any, urlParams map[string]string) map[string]any {
	if headerText == "" && len(buttons) == 0 {
		return nil
	}
	data := map[string]any{}
	if len(buttons) > 0 {
		data["type"] = "button"
		data["buttons"] = ResolveButtons(buttons, urlParams)
	}
	if headerText != "" {
		data["header"] = headerText
	}
	return data
}
