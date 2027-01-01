package buildsmokerunner

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"time"
	"unicode/utf8"
)

//go:embed internal/schemas/c5-tool-report.v1.schema.json
var c5Schema []byte

//go:embed internal/schemas/c7-build-manifest.v1.schema.json
var c7Schema []byte

const maxValidateBytes = 10 << 20

// ToolReportSchema returns a copy of the embedded tool-report.v1 schema.
func ToolReportSchema() []byte { return append([]byte(nil), c5Schema...) }

// BuildManifestSchema returns a copy of the embedded build-manifest.v1 schema.
func BuildManifestSchema() []byte { return append([]byte(nil), c7Schema...) }

// ValidateToolReport validates a JSON document against tool-report.v1.
func ValidateToolReport(data []byte) error { return validateAgainst(c5Schema, data) }

// ValidateBuildManifest validates a JSON document against build-manifest.v1.
func ValidateBuildManifest(data []byte) error { return validateAgainst(c7Schema, data) }

func validateAgainst(schemaBytes, data []byte) error {
	if len(data) > maxValidateBytes {
		return newErr(CodeLimit, "document exceeds %d bytes", maxValidateBytes)
	}
	var schema map[string]any
	if err := json.Unmarshal(schemaBytes, &schema); err != nil {
		return newErr(CodeSchema, "embedded schema is not valid JSON")
	}
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		return newErr(CodeSchema, "document is not valid JSON")
	}
	return checkSchema(schema, doc, "$")
}

func kindOf(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		if x == float64(int64(x)) {
			return "integer"
		}
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	}
	return "object"
}

func typeMatches(t, v any) bool {
	k := kindOf(v)
	match := func(name any) bool {
		s, _ := name.(string)
		return s == k || (s == "number" && k == "integer")
	}
	if list, ok := t.([]any); ok {
		for _, n := range list {
			if match(n) {
				return true
			}
		}
		return false
	}
	return match(t)
}

func checkSchema(s map[string]any, v any, path string) error {
	if t, ok := s["type"]; ok && !typeMatches(t, v) {
		return newErr(CodeSchema, "%s: wrong type", path)
	}
	if e, ok := s["enum"].([]any); ok {
		found := false
		for _, x := range e {
			if x == v {
				found = true
			}
		}
		if !found {
			return newErr(CodeSchema, "%s: value not allowed", path)
		}
	}
	switch val := v.(type) {
	case string:
		return checkString(s, val, path)
	case []any:
		return checkArray(s, val, path)
	case map[string]any:
		return checkObject(s, val, path)
	}
	return nil
}

func checkString(s map[string]any, val, path string) error {
	n := float64(utf8.RuneCountInString(val))
	if m, ok := s["minLength"].(float64); ok && n < m {
		return newErr(CodeSchema, "%s: too short", path)
	}
	if m, ok := s["maxLength"].(float64); ok && n > m {
		return newErr(CodeSchema, "%s: too long", path)
	}
	if p, ok := s["pattern"].(string); ok {
		re, err := regexp.Compile(p)
		if err != nil {
			return newErr(CodeSchema, "%s: schema pattern is invalid", path)
		}
		if !re.MatchString(val) {
			return newErr(CodeSchema, "%s: does not match the pattern", path)
		}
	}
	if f, ok := s["format"].(string); ok && f == "date-time" {
		if _, err := time.Parse(time.RFC3339, val); err != nil {
			return newErr(CodeSchema, "%s: not a date-time", path)
		}
	}
	return nil
}

func checkArray(s map[string]any, val []any, path string) error {
	if m, ok := s["minItems"].(float64); ok && float64(len(val)) < m {
		return newErr(CodeSchema, "%s: too few items", path)
	}
	if item, ok := s["items"].(map[string]any); ok {
		for i, e := range val {
			if err := checkSchema(item, e, path+"["+itoa(i)+"]"); err != nil {
				return err
			}
		}
	}
	return nil
}

func itoa(i int) string {
	b, _ := json.Marshal(i)
	return string(b)
}

func checkObject(s map[string]any, val map[string]any, path string) error {
	if req, ok := s["required"].([]any); ok {
		for _, r := range req {
			name, _ := r.(string)
			if _, present := val[name]; !present {
				return newErr(CodeSchema, "%s: missing key %q", path, clip(name, 60))
			}
		}
	}
	props, _ := s["properties"].(map[string]any)
	if ap, ok := s["additionalProperties"].(bool); ok && !ap {
		for k := range val {
			if _, known := props[k]; !known {
				return newErr(CodeSchema, "%s: unknown key %q", path, clip(k, 60))
			}
		}
	}
	for k, sub := range props {
		child, present := val[k]
		sm, isMap := sub.(map[string]any)
		if !present || !isMap {
			continue
		}
		if err := checkSchema(sm, child, path+"."+k); err != nil {
			return err
		}
	}
	return nil
}
