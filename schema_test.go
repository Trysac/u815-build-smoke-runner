package buildsmokerunner_test

import (
	"encoding/json"
	"strings"
	"testing"

	bsr "github.com/Trysac/u815-build-smoke-runner"
)

const zeros = "0000000000000000000000000000000000000000000000000000000000000000"

func baseReport() map[string]any {
	return map[string]any{
		"tool": "build-smoke-runner", "tool_version": "0.1.0", "date": "2024-05-01T10:00:00Z",
		"inputs": []any{map[string]any{"path": "game.exe", "sha256": zeros}}, "config_sha256": zeros,
		"verdict": "pass", "summary": "pass: ok",
		"findings": []any{map[string]any{"rule": "r", "severity": "info", "subject": "s", "value": nil, "limit": true, "message": "m"}},
	}
}

func reportErr(mod func(map[string]any)) error {
	r := baseReport()
	mod(r)
	data, _ := json.Marshal(r)
	return bsr.ValidateToolReport(data)
}

func TestToolReportSchemaAcceptsAndRejects(t *testing.T) {
	if err := reportErr(func(map[string]any) {}); err != nil {
		t.Fatalf("valid report rejected: %v", err)
	}
	bad := map[string]func(map[string]any){
		"missing key":      func(r map[string]any) { delete(r, "summary") },
		"extra key":        func(r map[string]any) { r["extra"] = 1 },
		"bad verdict":      func(r map[string]any) { r["verdict"] = "ok" },
		"newline summary":  func(r map[string]any) { r["summary"] = "a\nb" },
		"long summary":     func(r map[string]any) { r["summary"] = strings.Repeat("a", 201) },
		"empty summary":    func(r map[string]any) { r["summary"] = "" },
		"bad date":         func(r map[string]any) { r["date"] = "yesterday" },
		"trailing newline": func(r map[string]any) { r["config_sha256"] = zeros + "\n" },
		"short hash":       func(r map[string]any) { r["config_sha256"] = "abc" },
		"wrong type":       func(r map[string]any) { r["inputs"] = "x" },
		"bad severity":     func(r map[string]any) { r["findings"].([]any)[0].(map[string]any)["severity"] = "fatal" },
		"object value":     func(r map[string]any) { r["findings"].([]any)[0].(map[string]any)["value"] = map[string]any{} },
		"array value":      func(r map[string]any) { r["findings"].([]any)[0].(map[string]any)["limit"] = []any{1} },
		"finding verdict":  func(r map[string]any) { r["findings"].([]any)[0].(map[string]any)["verdict"] = "pass" },
	}
	for name, mod := range bad {
		err := reportErr(mod)
		if codeOf(err) != "schema-invalid" {
			t.Errorf("%s: want schema-invalid, got %v", name, err)
		}
	}
	if err := reportErr(func(r map[string]any) { r["findings"].([]any)[0].(map[string]any)["value"] = 1.5 }); err != nil {
		t.Errorf("number value: %v", err)
	}
	if err := bsr.ValidateToolReport([]byte("{")); codeOf(err) != "schema-invalid" {
		t.Errorf("invalid JSON: %v", err)
	}
	if err := bsr.ValidateToolReport([]byte(strings.Repeat(" ", 10<<20+1))); codeOf(err) != "limit-exceeded" {
		t.Errorf("size limit: %v", err)
	}
}

func TestSchemasAreEmbeddedAndStrict(t *testing.T) {
	for name, data := range map[string][]byte{"c5": bsr.ToolReportSchema(), "c7": bsr.BuildManifestSchema()} {
		var s map[string]any
		if err := json.Unmarshal(data, &s); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if s["additionalProperties"] != false {
			t.Errorf("%s must forbid other keys", name)
		}
	}
	var c5 map[string]any
	_ = json.Unmarshal(bsr.ToolReportSchema(), &c5)
	if c5["title"] != "tool-report.v1" {
		t.Errorf("title %v", c5["title"])
	}
}

func manifestJSON(path, sha string) []byte {
	m := map[string]any{
		"version": "1.0.0", "commit": "abc1234", "engine": "unity", "platform": "windows",
		"date": "2024-05-01T10:00:00Z", "boot_markers": []any{"SMOKE:menu_ready"},
		"files": []any{map[string]any{"path": path, "sha256": sha}},
	}
	data, _ := json.Marshal(m)
	return data
}

// The rules are those of the published contract, which also refuses ".." inside a name.
func TestManifestPathAndHashRules(t *testing.T) {
	for _, p := range []string{"a.txt", "dir/sub/file.bin", ".hidden", "dir/.cfg", "with space/x y.dat", "./a", "a/"} {
		if err := bsr.ValidateBuildManifest(manifestJSON(p, zeros)); err != nil {
			t.Errorf("path %q should be valid: %v", p, err)
		}
	}
	for _, p := range []string{"../x", "a/../b", "/abs", "C:/x", "a\\b", "", "..", "a..b", "..."} {
		if err := bsr.ValidateBuildManifest(manifestJSON(p, zeros)); err == nil {
			t.Errorf("path %q should be rejected", p)
		}
	}
	if err := bsr.ValidateBuildManifest(manifestJSON("a.txt", zeros+"\n")); err == nil {
		t.Error("a hash with a trailing newline must be rejected")
	}
	var m map[string]any
	_ = json.Unmarshal(manifestJSON("a", zeros), &m)
	m["engine"] = "godot"
	data, _ := json.Marshal(m)
	if err := bsr.ValidateBuildManifest(data); err == nil {
		t.Error("unknown engine must be rejected")
	}
	m["engine"] = "unreal"
	m["commit"] = "abc123"
	data, _ = json.Marshal(m)
	if err := bsr.ValidateBuildManifest(data); err == nil {
		t.Error("a 6 digit commit must be rejected")
	}
	m["commit"] = "abc1234\n"
	data, _ = json.Marshal(m)
	if err := bsr.ValidateBuildManifest(data); err == nil {
		t.Error("a commit with a trailing newline must be rejected")
	}
}
