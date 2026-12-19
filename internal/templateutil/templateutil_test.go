package templateutil

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestExtParamNames_PositionalParams(t *testing.T) {
	content := "Hello {{1}}, your order {{2}} is ready!"
	result := ExtParamNames(content)
	assert.Equal(t, []string{"1", "2"}, result)
}

func TestExtParamNames_NamedParams(t *testing.T) {
	content := "Hello {{name}}, your order {{order_id}} is ready!"
	result := ExtParamNames(content)
	assert.Equal(t, []string{"name", "order_id"}, result)
}

func TestExtParamNames_MixedParams(t *testing.T) {
	content := "Hello {{1}}, your order {{order_id}} is ready! Amount: {{3}}"
	result := ExtParamNames(content)
	assert.Equal(t, []string{"1", "order_id", "3"}, result)
}

func TestExtParamNames_NoParams(t *testing.T) {
	content := "Hello, your order is ready!"
	result := ExtParamNames(content)
	assert.Nil(t, result)
}

func TestExtParamNames_DuplicateParams(t *testing.T) {
	content := "Hello {{name}}, {{name}} your order {{order_id}} is ready!"
	result := ExtParamNames(content)
	assert.Equal(t, []string{"name", "order_id"}, result)
}

func TestExtParamNames_UnderscoreParams(t *testing.T) {
	content := "Hello {{customer_name}}, order {{order_number}} total {{total_amount}}"
	result := ExtParamNames(content)
	assert.Equal(t, []string{"customer_name", "order_number", "total_amount"}, result)
}

func TestResolveParamsFromMap_NamedMatch(t *testing.T) {
	paramNames := []string{"name", "order_id"}
	params := map[string]string{
		"name":     "John",
		"order_id": "ORD-123",
	}
	result := ResolveParamsFromMap(paramNames, params)
	assert.Equal(t, []string{"John", "ORD-123"}, result)
}

func TestResolveParamsFromMap_PositionalMatch(t *testing.T) {
	paramNames := []string{"1", "2"}
	params := map[string]string{
		"1": "John",
		"2": "ORD-123",
	}
	result := ResolveParamsFromMap(paramNames, params)
	assert.Equal(t, []string{"John", "ORD-123"}, result)
}

func TestResolveParamsFromMap_FallbackToPositional(t *testing.T) {
	paramNames := []string{"name", "order_id"}
	params := map[string]string{
		"1": "John",
		"2": "ORD-123",
	}
	result := ResolveParamsFromMap(paramNames, params)
	assert.Equal(t, []string{"John", "ORD-123"}, result)
}

func TestResolveParamsFromMap_MissingParams(t *testing.T) {
	paramNames := []string{"name", "order_id"}
	params := map[string]string{
		"name": "John",
	}
	result := ResolveParamsFromMap(paramNames, params)
	assert.Equal(t, []string{"John", ""}, result)
}

func TestResolveParamsFromMap_EmptyInputs(t *testing.T) {
	result1 := ResolveParamsFromMap([]string{}, map[string]string{"a": "b"})
	assert.Nil(t, result1)

	result2 := ResolveParamsFromMap([]string{"a"}, map[string]string{})
	assert.Nil(t, result2)

	result3 := ResolveParamsFromMap([]string{}, map[string]string{})
	assert.Nil(t, result3)
}

func TestResolveParams(t *testing.T) {
	bodyContent := "Hello {{name}}, order {{order_id}}"
	params := map[string]any{
		"name":     "John",
		"order_id": "ORD-123",
	}
	result := ResolveParams(bodyContent, params)
	assert.Equal(t, []string{"John", "ORD-123"}, result)
}

func TestResolveParams_Positional(t *testing.T) {
	bodyContent := "Hello {{name}}, order {{order_id}}"
	params := map[string]any{
		"1": "John",
		"2": "ORD-123",
	}
	result := ResolveParams(bodyContent, params)
	assert.Equal(t, []string{"John", "ORD-123"}, result)
}

func TestResolveParams_Empty(t *testing.T) {
	result := ResolveParams("Hello {{name}}", map[string]any{})
	assert.Nil(t, result)

	result = ResolveParams("Hello world", map[string]any{"a": "b"})
	assert.Nil(t, result)
}

func TestReplaceWithStringParams(t *testing.T) {
	content := "Hello {{name}}, your order {{order_id}} is ready!"
	params := map[string]string{
		"name":     "John",
		"order_id": "ORD-123",
	}
	result := ReplaceWithStringParams(content, params)
	assert.Equal(t, "Hello John, your order ORD-123 is ready!", result)
}

func TestReplaceWithStringParams_Empty(t *testing.T) {
	assert.Equal(t, "", ReplaceWithStringParams("", map[string]string{"a": "b"}))
	assert.Equal(t, "hello", ReplaceWithStringParams("hello", map[string]string{}))
}

func TestReplaceWithJSONBParams(t *testing.T) {
	bodyContent := "Hello {{name}}, order {{order_id}}"
	content := "Hello {{name}}, order {{order_id}}"
	params := map[string]any{
		"name":     "John",
		"order_id": "ORD-123",
	}
	result := ReplaceWithJSONBParams(bodyContent, content, params)
	assert.Equal(t, "Hello John, order ORD-123", result)
}

func TestReplaceWithJSONBParams_Empty(t *testing.T) {
	result := ReplaceWithJSONBParams("Hello {{name}}", "Hello {{name}}", map[string]any{})
	assert.Equal(t, "Hello {{name}}", result)
}

func TestValidateNoMixedParams_PositionalOnly(t *testing.T) {
	err := ValidateNoMixedParams("Hello {{1}}, your order {{2}} is ready!")
	assert.NoError(t, err)
}

func TestValidateNoMixedParams_NamedOnly(t *testing.T) {
	err := ValidateNoMixedParams("Hello {{name}}, your order {{order_id}} is ready!")
	assert.NoError(t, err)
}

func TestValidateNoMixedParams_Mixed(t *testing.T) {
	err := ValidateNoMixedParams("Hello {{1}}, your order {{order_id}} is ready!")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "cannot mix positional")
}

func TestValidateNoMixedParams_NoParams(t *testing.T) {
	err := ValidateNoMixedParams("Hello, your order is ready!")
	assert.NoError(t, err)
}

func TestValidateNoMixedParams_Empty(t *testing.T) {
	err := ValidateNoMixedParams("")
	assert.NoError(t, err)
}

func TestValidateHeaderParamCount_None(t *testing.T) {
	assert.NoError(t, ValidateHeaderParamCount("Welcome to Whatomate"))
}

func TestValidateHeaderParamCount_OnePositional(t *testing.T) {
	assert.NoError(t, ValidateHeaderParamCount("Order {{1}} update"))
}

func TestValidateHeaderParamCount_OneNamed(t *testing.T) {
	assert.NoError(t, ValidateHeaderParamCount("Hi {{customer_name}}!"))
}

func TestValidateHeaderParamCount_OneNameRepeated(t *testing.T) {
	// Same variable referenced twice still counts as a single variable.
	assert.NoError(t, ValidateHeaderParamCount("{{name}}, hi {{name}}"))
}

func TestValidateHeaderParamCount_Two(t *testing.T) {
	err := ValidateHeaderParamCount("Order {{1}} for {{2}}")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "at most one variable")
	assert.Contains(t, err.Error(), "found 2")
}

func TestValidateHeaderParamCount_TwoNamed(t *testing.T) {
	err := ValidateHeaderParamCount("{{a}} and {{b}}")
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "at most one variable")
}

func TestHeaderText(t *testing.T) {
	assert.Equal(t, "Our Summer sale", HeaderText("TEXT", "Our {{season}} sale", map[string]string{"season": "Summer"}, nil))
	assert.Equal(t, "Order ORD-1", HeaderText("text", "Order {{1}}", nil, map[string]string{"1": "ORD-1"}), "falls back to body params")
	assert.Equal(t, "Order {{1}}", HeaderText("TEXT", "Order {{1}}", nil, nil), "unresolved variable is left as is")
	assert.Equal(t, "Welcome", HeaderText("TEXT", "Welcome", nil, nil))
	assert.Equal(t, "", HeaderText("IMAGE", "", nil, nil))
	assert.Equal(t, "", HeaderText("", "", nil, nil))
}

func TestTemplateMessageData(t *testing.T) {
	assert.Nil(t, TemplateMessageData("", nil, nil))

	data := TemplateMessageData("Hi", nil, nil)
	assert.Equal(t, map[string]any{"header": "Hi"}, data)

	buttons := []any{
		map[string]any{"type": "QUICK_REPLY", "text": "Stop"},
		map[string]any{"type": "URL", "text": "Track", "url": "https://x.test/o/{{1}}"},
	}
	data = TemplateMessageData("", buttons, map[string]string{"1": "ORD-9"})
	assert.Equal(t, "button", data["type"])
	got := data["buttons"].([]any)
	assert.Equal(t, "https://x.test/o/ORD-9", got[1].(map[string]any)["url"])
	assert.Equal(t, "https://x.test/o/{{1}}", buttons[1].(map[string]any)["url"], "template buttons are not mutated")
	_, hasHeader := data["header"]
	assert.False(t, hasHeader)
}

func TestResolveButtons_URLs(t *testing.T) {
	buttons := []any{
		map[string]any{"type": "URL", "text": "Static", "url": "https://x.test/shop"},
		map[string]any{"type": "URL", "text": "Unfilled", "url": "https://x.test/o/{{1}}"},
		map[string]any{"type": "URL", "text": "Dollar", "url": "https://x.test/r/{{1}}"},
	}
	got := ResolveButtons(buttons, map[string]string{"2": "ref$1abc"})

	assert.Equal(t, "https://x.test/shop", got[0].(map[string]any)["url"])
	_, hasURL := got[1].(map[string]any)["url"]
	assert.False(t, hasURL, "a URL with an unfilled variable is dropped")
	assert.Equal(t, "Unfilled", got[1].(map[string]any)["text"])
	assert.Equal(t, "https://x.test/r/ref$1abc", got[2].(map[string]any)["url"], "$ in the value is literal")
	assert.Equal(t, "https://x.test/o/{{1}}", buttons[1].(map[string]any)["url"], "template buttons are not mutated")
}
