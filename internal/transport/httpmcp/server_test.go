package httpmcp

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

func TestResolveClientIPTrustedProxies(t *testing.T) {
	h := NewHandler(nil, "https://app.example.com")
	h.SetTrustedProxies([]string{"192.0.2.5/32", "127.0.0.1/32"})

	// From trusted proxy with spoofed left-most hop + real client hop
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.RemoteAddr = "192.0.2.5:43210"
	req.Header.Set("X-Forwarded-For", "1.2.3.4, 198.51.100.42")
	if got := h.resolveClientIP(req); got != "198.51.100.42" {
		t.Fatalf("expected rightmost untrusted IP 198.51.100.42, got %q", got)
	}

	// From untrusted peer -> ignore X-Forwarded-For completely
	reqUntrusted := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	reqUntrusted.RemoteAddr = "203.0.113.9:55555"
	reqUntrusted.Header.Set("X-Forwarded-For", "198.51.100.42")
	if got := h.resolveClientIP(reqUntrusted); got != "203.0.113.9" {
		t.Fatalf("expected direct peer IP 203.0.113.9, got %q", got)
	}
}

func TestToolCatalogSchemaCompleteness(t *testing.T) {
	catalog := toolCatalog()
	if len(catalog) == 0 {
		t.Fatal("toolCatalog returned empty slice")
	}
	if _, err := json.Marshal(catalog); err != nil {
		t.Fatalf("toolCatalog failed JSON marshal: %v", err)
	}

	toolsByName := make(map[string]map[string]any, len(catalog))
	for _, tool := range catalog {
		name, _ := tool["name"].(string)
		desc, _ := tool["description"].(string)
		schema, _ := tool["inputSchema"].(map[string]any)
		if name == "" || desc == "" || schema == nil {
			t.Fatalf("tool entry missing name/description/inputSchema: %+v", tool)
		}
		if _, dup := toolsByName[name]; dup {
			t.Fatalf("duplicate tool name in toolCatalog: %s", name)
		}
		toolsByName[name] = schema
		validateSchemaNode(t, name, schema, true)
	}

	// patch_node contract checks
	patchProps := mustObjProps(t, toolsByName["patch_node"], "patch_node")
	opsSchema := mustMap(t, patchProps["operations"], "patch_node.operations")
	opItemSchema := mustMap(t, opsSchema["items"], "patch_node.operations.items")
	opItemProps := mustObjProps(t, opItemSchema, "patch_node.operations.items")
	opEnum := mustStringSlice(t, mustMap(t, opItemProps["op"], "patch_node.operations.items.op")["enum"], "op.enum")
	wantOps := []string{
		"replace_section", "append_to_section", "prepend_to_section", "insert_after_heading", "delete_section",
		"replace_lines", "delete_lines", "insert_lines_before", "insert_lines_after",
	}
	if !reflect.DeepEqual(opEnum, wantOps) {
		t.Fatalf("unexpected patch_node op enum: got %v want %v", opEnum, wantOps)
	}
	for _, key := range []string{"op", "target", "content", "include_heading"} {
		if _, ok := opItemProps[key]; !ok {
			t.Fatalf("patch_node.operations.items missing property %q", key)
		}
	}
	targetProps := mustObjProps(t, mustMap(t, opItemProps["target"], "patch_node.operations.items.target"), "target")
	modeEnum := mustStringSlice(t, mustMap(t, targetProps["mode"], "target.mode")["enum"], "target.mode.enum")
	if !reflect.DeepEqual(modeEnum, []string{"heading", "lines"}) {
		t.Fatalf("unexpected target.mode enum: %v", modeEnum)
	}
	for _, key := range []string{"mode", "heading_path", "heading_anchor", "occurrence", "start_line", "end_line", "expected_snippet_sha256"} {
		if _, ok := targetProps[key]; !ok {
			t.Fatalf("patch_node.operations.items.target missing property %q", key)
		}
	}

	// periodic_append contract checks
	paProps := mustObjProps(t, toolsByName["periodic_append"], "periodic_append")
	hl := mustMap(t, paProps["heading_level"], "periodic_append.heading_level")
	if hl["type"] != "integer" || hl["minimum"] != 1 || hl["maximum"] != 6 {
		t.Fatalf("unexpected periodic_append.heading_level schema: %+v", hl)
	}
	ehDesc, _ := mustMap(t, paProps["entry_heading"], "periodic_append.entry_heading")["description"].(string)
	if !strings.Contains(ehDesc, "###") || !strings.Contains(ehDesc, "H3") || !strings.Contains(ehDesc, "heading_level") {
		t.Fatalf("periodic_append.entry_heading description must document default ### (H3) and heading_level, got %q", ehDesc)
	}

	// Sibling array-of-object tools must declare concrete item properties
	artProps := mustObjProps(t, toolsByName["publish_html_artifact"], "publish_html_artifact")
	mustObjProps(t, mustMap(t, mustMap(t, artProps["files"], "publish_html_artifact.files")["items"], "files.items"), "publish_html_artifact.files.items")

	canvasProps := mustObjProps(t, toolsByName["upsert_canvas_diagram"], "upsert_canvas_diagram")
	for _, field := range []string{"groups", "nodes", "edges"} {
		mustObjProps(t, mustMap(t, mustMap(t, canvasProps[field], "upsert_canvas_diagram."+field)["items"], field+".items"), "upsert_canvas_diagram."+field+".items")
	}
}

func validateSchemaNode(t *testing.T, path string, schema map[string]any, isRoot bool) {
	t.Helper()
	typ, _ := schema["type"].(string)
	switch typ {
	case "object":
		props, hasProps := schema["properties"].(map[string]any)
		_, hasAddl := schema["additionalProperties"]
		if !isRoot && (!hasProps || len(props) == 0) && !hasAddl {
			t.Fatalf("schema %s is an opaque object without properties or additionalProperties", path)
		}
		if reqRaw, ok := schema["required"].([]string); ok {
			for _, req := range reqRaw {
				if _, exists := props[req]; !exists {
					t.Fatalf("schema %s marks %q as required, but it is missing from properties", path, req)
				}
			}
		}
		for propName, rawProp := range props {
			propMap, ok := rawProp.(map[string]any)
			if !ok {
				t.Fatalf("schema %s property %q is not a map", path, propName)
			}
			validateSchemaNode(t, path+"."+propName, propMap, false)
		}
	case "array":
		items, ok := schema["items"].(map[string]any)
		if !ok {
			t.Fatalf("schema %s is an array without items schema", path)
		}
		itemType, _ := items["type"].(string)
		if itemType == "" {
			t.Fatalf("schema %s array items missing type", path)
		}
		validateSchemaNode(t, path+"[]", items, false)
	}
}

func mustMap(t *testing.T, v any, path string) map[string]any {
	t.Helper()
	m, ok := v.(map[string]any)
	if !ok {
		t.Fatalf("%s is not an object map: %T", path, v)
	}
	return m
}

func mustObjProps(t *testing.T, schema map[string]any, path string) map[string]any {
	t.Helper()
	props, ok := schema["properties"].(map[string]any)
	if !ok || len(props) == 0 {
		t.Fatalf("%s must define non-empty properties", path)
	}
	return props
}

func mustStringSlice(t *testing.T, v any, path string) []string {
	t.Helper()
	s, ok := v.([]string)
	if !ok {
		t.Fatalf("%s is not []string: %T", path, v)
	}
	return s
}
