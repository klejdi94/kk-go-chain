package tools

import (
	"testing"
)

func TestValidateParameters(t *testing.T) {
	definition := ToolDefinition{
		Name:        "test_tool",
		Description: "Test tool",
		Parameters: []ToolParameter{
			{Name: "required_string", Type: "string", Required: true},
			{Name: "optional_number", Type: "number", Required: false},
			{Name: "required_boolean", Type: "boolean", Required: true},
		},
	}

	t.Run("valid parameters", func(t *testing.T) {
		params := map[string]interface{}{
			"required_string":  "test",
			"optional_number":  42,
			"required_boolean": true,
		}

		err := ValidateParameters(params, definition)
		if err != nil {
			t.Errorf("Expected no error, got %v", err)
		}
	})

	t.Run("missing required parameter", func(t *testing.T) {
		params := map[string]interface{}{
			"required_string": "test",
		}

		err := ValidateParameters(params, definition)
		if err == nil {
			t.Error("Expected error for missing required parameter")
		}

		validationErr, ok := err.(*ValidationError)
		if !ok {
			t.Errorf("Expected ValidationError, got %T", err)
		}
		if validationErr.Parameter != "required_boolean" {
			t.Errorf("Expected parameter 'required_boolean', got %s", validationErr.Parameter)
		}
	})

	t.Run("invalid parameter type", func(t *testing.T) {
		params := map[string]interface{}{
			"required_string":  123, // Should be string
			"required_boolean": true,
		}

		err := ValidateParameters(params, definition)
		if err == nil {
			t.Error("Expected error for invalid parameter type")
		}

		validationErr, ok := err.(*ValidationError)
		if !ok {
			t.Errorf("Expected ValidationError, got %T", err)
		}
		if validationErr.Parameter != "required_string" {
			t.Errorf("Expected parameter 'required_string', got %s", validationErr.Parameter)
		}
	})
}

func TestIsValidType(t *testing.T) {
	tests := []struct {
		value        interface{}
		expectedType string
		valid        bool
	}{
		{"hello", "string", true},
		{123, "string", false},
		{42, "number", true},
		{42.5, "number", true},
		{"42", "number", false},
		{true, "boolean", true},
		{"true", "boolean", false},
		{map[string]interface{}{"key": "value"}, "object", true},
		{[]interface{}{1, 2, 3}, "object", false},
		{[]interface{}{1, 2, 3}, "array", true},
		{map[string]interface{}{}, "array", false},
	}

	for _, tt := range tests {
		t.Run("", func(t *testing.T) {
			valid := isValidType(tt.value, tt.expectedType)
			if valid != tt.valid {
				t.Errorf("isValidType(%v, %s) = %v, expected %v",
					tt.value, tt.expectedType, valid, tt.valid)
			}
		})
	}
}

func TestValidationError(t *testing.T) {
	err := &ValidationError{
		Parameter: "test_param",
		Message:   "test message",
	}

	expected := "parameter 'test_param': test message"
	if err.Error() != expected {
		t.Errorf("Expected error message '%s', got '%s'", expected, err.Error())
	}
}

func TestSerializeDeserializeToolCall(t *testing.T) {
	original := ToolCall{
		ID:   "call_123",
		Name: "test_tool",
		Parameters: map[string]interface{}{
			"param1": "value1",
			"param2": 42,
			"param3": true,
		},
	}

	// Serialize
	data, err := SerializeToolCall(original)
	if err != nil {
		t.Fatalf("Failed to serialize: %v", err)
	}

	// Deserialize
	deserialized, err := DeserializeToolCall(data)
	if err != nil {
		t.Fatalf("Failed to deserialize: %v", err)
	}

	// Compare
	if deserialized.ID != original.ID {
		t.Errorf("ID mismatch: expected %s, got %s", original.ID, deserialized.ID)
	}
	if deserialized.Name != original.Name {
		t.Errorf("Name mismatch: expected %s, got %s", original.Name, deserialized.Name)
	}

	// Check parameters
	if len(deserialized.Parameters) != len(original.Parameters) {
		t.Errorf("Parameter count mismatch: expected %d, got %d",
			len(original.Parameters), len(deserialized.Parameters))
	}

	for key, expectedValue := range original.Parameters {
		actualValue, exists := deserialized.Parameters[key]
		if !exists {
			t.Errorf("Missing parameter: %s", key)
			continue
		}

		// JSON unmarshaling converts numbers to float64
		if key == "param2" {
			if actualValue != float64(42) {
				t.Errorf("Parameter %s: expected %v, got %v", key, float64(42), actualValue)
			}
		} else if actualValue != expectedValue {
			t.Errorf("Parameter %s: expected %v, got %v", key, expectedValue, actualValue)
		}
	}
}
