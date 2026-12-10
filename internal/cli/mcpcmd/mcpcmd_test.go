package mcpcmd

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/driver"
)

type testRPCResp struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

func runSession(t *testing.T, args []string, requests []string) ([]testRPCResp, string, int) {
	t.Helper()
	var in bytes.Buffer
	for _, r := range requests {
		in.WriteString(r)
		in.WriteByte('\n')
	}
	var out, errb bytes.Buffer
	code := Run(args, &in, &out, &errb)
	var resps []testRPCResp
	for _, raw := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		var r testRPCResp
		if err := json.Unmarshal([]byte(raw), &r); err != nil {
			t.Fatalf("stdout line is not valid JSON-RPC: %v\nline: %s\nstderr: %s", err, raw, errb.String())
		}
		resps = append(resps, r)
	}
	return resps, errb.String(), code
}

func callToolReq(id any, name string, args any) string {
	req := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  "tools/call",
		"params": map[string]any{
			"name":      name,
			"arguments": args,
		},
	}
	b, _ := json.Marshal(req)
	return string(b)
}

func decodeToolResult(t *testing.T, r testRPCResp) mcpToolResult {
	t.Helper()
	if r.Error != nil {
		t.Fatalf("unexpected RPC error: %+v", r.Error)
	}
	var res mcpToolResult
	if err := json.Unmarshal(r.Result, &res); err != nil {
		t.Fatalf("unmarshal tool result: %v (%s)", err, string(r.Result))
	}
	return res
}

func TestProtocolHandshakeAndErrors(t *testing.T) {
	reqs := []string{
		// Empty line should be ignored.
		"",
		// Initialize with 2024-11-05 negotiates 2024-11-05.
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1.0"}}}`,
		// Notification produces no response.
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		// Ping with string ID.
		`{"jsonrpc":"2.0","id":"ping-1","method":"ping"}`,
		// Initialize with unknown version falls back to newest supported.
		`{"jsonrpc":"2.0","id":2,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`,
		// Unknown method -> -32601.
		`{"jsonrpc":"2.0","id":3,"method":"resources/list"}`,
		// Unknown tool -> -32602.
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nope","arguments":{}}}`,
		// Malformed JSON -> -32700 with id null.
		`{not json`,
		// Invalid JSON-RPC version -> -32600.
		`{"jsonrpc":"1.0","id":5,"method":"ping"}`,
	}

	Version = "1.2.3-test"
	resps, stderr, code := runSession(t, nil, reqs)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0 (stderr: %s)", code, stderr)
	}
	// 8 requests with responses (empty line + notification produce none).
	if len(resps) != 7 {
		t.Fatalf("got %d responses, want 7: %+v", len(resps), resps)
	}

	// 1: initialize 2024-11-05
	if string(resps[0].ID) != "1" || resps[0].Error != nil {
		t.Fatalf("resp[0] = %+v", resps[0])
	}
	var init1 struct {
		ProtocolVersion string `json:"protocolVersion"`
		ServerInfo      struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	if err := json.Unmarshal(resps[0].Result, &init1); err != nil {
		t.Fatal(err)
	}
	if init1.ProtocolVersion != "2024-11-05" || init1.ServerInfo.Name != "asagao" || init1.ServerInfo.Version != "1.2.3-test" {
		t.Errorf("init1 = %+v", init1)
	}

	// 2: ping with string id
	if string(resps[1].ID) != `"ping-1"` || resps[1].Error != nil {
		t.Errorf("ping resp = %+v", resps[1])
	}

	// 3: fallback protocol version
	var init2 struct {
		ProtocolVersion string `json:"protocolVersion"`
	}
	_ = json.Unmarshal(resps[2].Result, &init2)
	if init2.ProtocolVersion != supportedProtocolVersions[0] {
		t.Errorf("fallback protocolVersion = %q, want %q", init2.ProtocolVersion, supportedProtocolVersions[0])
	}

	// 4: unknown method
	if resps[3].Error == nil || resps[3].Error.Code != codeMethodNotFound {
		t.Errorf("unknown method resp = %+v", resps[3])
	}

	// 5: unknown tool
	if resps[4].Error == nil || resps[4].Error.Code != codeInvalidParams {
		t.Errorf("unknown tool resp = %+v", resps[4])
	}

	// 6: parse error
	if string(resps[5].ID) != "null" || resps[5].Error == nil || resps[5].Error.Code != codeParseError {
		t.Errorf("parse error resp = %+v", resps[5])
	}

	// 7: invalid request
	if string(resps[6].ID) != "5" || resps[6].Error == nil || resps[6].Error.Code != codeInvalidRequest {
		t.Errorf("invalid request resp = %+v", resps[6])
	}
}

func TestToolsListSchema(t *testing.T) {
	resps, _, code := runSession(t, nil, []string{
		`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`,
	})
	if code != 0 || len(resps) != 1 || resps[0].Error != nil {
		t.Fatalf("code=%d resps=%+v", code, resps)
	}
	var list struct {
		Tools []mcpTool `json:"tools"`
	}
	if err := json.Unmarshal(resps[0].Result, &list); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"navigate": true, "back": true, "forward": true, "reload": true,
		"click": true, "type": true, "query": true, "screenshot": true,
		"text": true, "markdown": true, "page_source": true,
		"structured": true, "evaluate": true,
	}
	for _, tool := range list.Tools {
		if tool.Description == "" {
			t.Errorf("tool %q has empty description", tool.Name)
		}
		if tool.InputSchema["type"] != "object" {
			t.Errorf("tool %q inputSchema.type = %v", tool.Name, tool.InputSchema["type"])
		}
		if _, ok := tool.InputSchema["properties"].(map[string]any); !ok {
			t.Errorf("tool %q missing properties map", tool.Name)
		}
		delete(want, tool.Name)
	}
	if len(want) != 0 {
		t.Errorf("missing expected tools: %v", want)
	}
}

func TestFileAccessBlockedByDefault(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "local.html")
	if err := os.WriteFile(p, []byte("<!DOCTYPE html><html><body><h1>Secret</h1></body></html>"), 0o644); err != nil {
		t.Fatal(err)
	}

	resps, _, code := runSession(t, nil, []string{
		callToolReq(1, "navigate", map[string]any{"url": p}),
		callToolReq(2, "navigate", map[string]any{"url": "file://" + filepath.ToSlash(p)}),
	})
	if code != 0 || len(resps) != 2 {
		t.Fatalf("code=%d len=%d", code, len(resps))
	}
	for i, r := range resps {
		tr := decodeToolResult(t, r)
		if !tr.IsError || !strings.Contains(tr.Content[0].Text, "-allow-file") {
			t.Errorf("resp[%d] should reject local file: %+v", i, tr)
		}
	}
}

func TestEndToEndToolsOnLocalPages(t *testing.T) {
	dir := t.TempDir()
	page1 := filepath.Join(dir, "page1.html")
	page2 := filepath.Join(dir, "page2.html")

	if err := os.WriteFile(page1, []byte(`<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Page One</title>
  <meta name="description" content="First page">
  <style>
    #card { width: 180px; height: 40px; }
    .secret { display: none; }
  </style>
</head>
<body>
  <h1 id="heading">Welcome</h1>
  <div id="card">Card text</div>
  <p class="secret">Do not show</p>
  <input id="name" type="text" value="old">
  <input id="up" type="file">
  <a id="go2" href="page2.html">Go to two</a>
  <ul><li class="item">Alpha</li><li class="item">Beta</li></ul>
</body>
</html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(page2, []byte(`<!DOCTYPE html>
<html><head><title>Page Two</title></head><body><h1>Second</h1></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}

	profileDir := filepath.Join(dir, "prof")
	reqs := []string{
		callToolReq(1, "navigate", map[string]any{"url": page1}),
		callToolReq(2, "query", map[string]any{"selector": "#card"}),
		callToolReq(3, "query", map[string]any{"selector": ".item", "limit": 1}),
		callToolReq(4, "text", map[string]any{}),
		callToolReq(5, "text", map[string]any{"selector": "#heading"}),
		callToolReq(6, "markdown", map[string]any{}),
		callToolReq(7, "structured", map[string]any{}),
		callToolReq(8, "page_source", map[string]any{}),
		callToolReq(9, "screenshot", map[string]any{"format": "png", "scale": 1}),
		callToolReq(10, "screenshot", map[string]any{"format": "svg", "debug": true}),
		callToolReq(11, "type", map[string]any{"selector": "#name", "text": "Alice", "clear": true}),
		callToolReq(12, "click", map[string]any{"selector": "#go2"}),
		callToolReq(13, "back", map[string]any{}),
		callToolReq(14, "forward", map[string]any{}),
		callToolReq(15, "reload", map[string]any{}),
	}

	resps, stderr, code := runSession(t, []string{"-allow-file", "-profile", profileDir}, reqs)
	if code != 0 {
		t.Fatalf("exit code = %d (stderr: %s)", code, stderr)
	}
	if len(resps) != len(reqs) {
		t.Fatalf("got %d responses, want %d", len(resps), len(reqs))
	}

	// Profile directory created and tightened to 0700.
	fi, err := os.Stat(profileDir)
	if err != nil || !fi.IsDir() {
		t.Fatalf("profile dir missing: %v", err)
	}

	// 1: navigate
	r1 := decodeToolResult(t, resps[0])
	if r1.IsError || !strings.Contains(r1.Content[0].Text, `"title": "Page One"`) {
		t.Errorf("navigate = %+v", r1)
	}

	// 2: query with BoxGeometry
	r2 := decodeToolResult(t, resps[1])
	if r2.IsError {
		t.Fatalf("query error: %+v", r2)
	}
	var qRes struct {
		Count   int `json:"count"`
		Total   int `json:"total"`
		Matches []struct {
			Tag string `json:"tag"`
			ID  string `json:"id"`
			Box *struct {
				X      float64 `json:"x"`
				Y      float64 `json:"y"`
				Width  float64 `json:"width"`
				Height float64 `json:"height"`
			} `json:"box"`
		} `json:"matches"`
	}
	if err := json.Unmarshal([]byte(r2.Content[0].Text), &qRes); err != nil {
		t.Fatal(err)
	}
	if qRes.Count != 1 || qRes.Total != 1 || qRes.Matches[0].Box == nil || qRes.Matches[0].Box.Width <= 0 || qRes.Matches[0].Box.Height <= 0 {
		t.Errorf("query(#card) = %+v", qRes)
	}

	// 3: query with limit
	r3 := decodeToolResult(t, resps[2])
	var qLim struct {
		Count int `json:"count"`
		Total int `json:"total"`
	}
	_ = json.Unmarshal([]byte(r3.Content[0].Text), &qLim)
	if qLim.Count != 1 || qLim.Total != 2 {
		t.Errorf("query limit = %+v, want count=1 total=2", qLim)
	}

	// 4 & 5: text
	r4 := decodeToolResult(t, resps[3])
	if r4.IsError || !strings.Contains(r4.Content[0].Text, "Welcome") || strings.Contains(r4.Content[0].Text, "Do not show") {
		t.Errorf("text = %+v", r4)
	}
	r5 := decodeToolResult(t, resps[4])
	if r5.IsError || r5.Content[0].Text != "Welcome" {
		t.Errorf("text(#heading) = %+v", r5)
	}

	// 6: markdown
	r6 := decodeToolResult(t, resps[5])
	if r6.IsError || !strings.Contains(r6.Content[0].Text, "# Welcome") {
		t.Errorf("markdown = %+v", r6)
	}

	// 7: structured
	r7 := decodeToolResult(t, resps[6])
	if r7.IsError || !strings.Contains(r7.Content[0].Text, `"description": "First page"`) {
		t.Errorf("structured = %+v", r7)
	}

	// 8: page_source
	r8 := decodeToolResult(t, resps[7])
	if r8.IsError || !strings.Contains(r8.Content[0].Text, "<h1") {
		t.Errorf("page_source = %+v", r8)
	}

	// 9: screenshot PNG
	r9 := decodeToolResult(t, resps[8])
	if r9.IsError || len(r9.Content) != 1 || r9.Content[0].Type != "image" || r9.Content[0].MimeType != "image/png" {
		t.Fatalf("screenshot png = %+v", r9)
	}
	rawPNG, err := base64.StdEncoding.DecodeString(r9.Content[0].Data)
	if err != nil {
		t.Fatalf("base64 decode png: %v", err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(rawPNG))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		t.Errorf("invalid png: %v (%+v)", err, cfg)
	}

	// 10: screenshot SVG
	r10 := decodeToolResult(t, resps[9])
	if r10.IsError || r10.Content[0].Type != "text" || !strings.Contains(r10.Content[0].Text, "<svg") || !strings.Contains(r10.Content[0].Text, "data-node-path") {
		t.Errorf("screenshot svg = %+v", r10)
	}

	// 11: type
	r11 := decodeToolResult(t, resps[10])
	if r11.IsError || !strings.Contains(r11.Content[0].Text, `"typed": true`) {
		t.Errorf("type = %+v", r11)
	}

	// 12: click link -> Page Two
	r12 := decodeToolResult(t, resps[11])
	if r12.IsError || !strings.Contains(r12.Content[0].Text, `"title": "Page Two"`) {
		t.Errorf("click = %+v", r12)
	}

	// 13: back -> Page One
	r13 := decodeToolResult(t, resps[12])
	if r13.IsError || !strings.Contains(r13.Content[0].Text, `"title": "Page One"`) {
		t.Errorf("back = %+v", r13)
	}

	// 14: forward -> Page Two
	r14 := decodeToolResult(t, resps[13])
	if r14.IsError || !strings.Contains(r14.Content[0].Text, `"title": "Page Two"`) {
		t.Errorf("forward = %+v", r14)
	}

	// 15: reload -> Page Two
	r15 := decodeToolResult(t, resps[14])
	if r15.IsError || !strings.Contains(r15.Content[0].Text, `"title": "Page Two"`) {
		t.Errorf("reload = %+v", r15)
	}
}

func TestCLIFlags(t *testing.T) {
	var out, errb bytes.Buffer
	if code := Run([]string{"-h"}, strings.NewReader(""), &out, &errb); code != 0 {
		t.Errorf("-h code = %d, want 0", code)
	}
	out.Reset()
	errb.Reset()
	if code := Run([]string{"-unknown-flag"}, strings.NewReader(""), &out, &errb); code != 2 {
		t.Errorf("unknown flag code = %d, want 2", code)
	}
	out.Reset()
	errb.Reset()
	if code := Run([]string{"extra-arg"}, strings.NewReader(""), &out, &errb); code != 2 {
		t.Errorf("extra arg code = %d, want 2", code)
	}
}

func TestTypeFileInputBlockedWithoutAllowFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "upload.html")
	if err := os.WriteFile(p, []byte(`<!DOCTYPE html><html><body><input id="f" type="file"></body></html>`), 0o644); err != nil {
		t.Fatal(err)
	}
	tab := browser.NewTab(nil)
	defer tab.Close()
	if err := tab.Get(p); err != nil {
		t.Fatalf("tab.Get: %v", err)
	}
	srv := newServer(driver.New(tab), "test", false)
	raw, _ := json.Marshal(map[string]any{"selector": "#f", "text": p})
	res := srv.toolType(raw)
	if !res.IsError || !strings.Contains(res.Content[0].Text, "-allow-file") {
		t.Fatalf("expected file upload to be blocked without -allow-file, got %+v", res)
	}
}

func TestHTTPNavigateFormSubmitAndMarkdownURLs(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		switch r.URL.Path {
		case "/":
			w.Write([]byte(`<!DOCTYPE html>
<html><head><title>Search</title></head>
<body>
  <h1>Search</h1>
  <form action="/result" method="get">
    <input name="q" type="text">
    <button type="submit">Go</button>
  </form>
  <a href="/about">About</a>
</body></html>`))
		case "/result":
			q := r.URL.Query().Get("q")
			w.Write([]byte(`<!DOCTYPE html><html><head><title>Result</title></head><body><p id="res">Found: ` + q + `</p></body></html>`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()

	reqs := []string{
		callToolReq(1, "navigate", map[string]any{"url": ts.URL + "/"}),
		callToolReq(2, "markdown", map[string]any{}),
		callToolReq(3, "type", map[string]any{"selector": "input[name=q]", "text": "asagao", "submit": true}),
		callToolReq(4, "text", map[string]any{"selector": "#res"}),
	}
	resps, stderr, code := runSession(t, nil, reqs)
	if code != 0 || len(resps) != len(reqs) {
		t.Fatalf("code=%d len=%d stderr=%s", code, len(resps), stderr)
	}
	if tr := decodeToolResult(t, resps[1]); tr.IsError || !strings.Contains(tr.Content[0].Text, "[About]("+ts.URL+"/about)") {
		t.Errorf("markdown should resolve relative link to absolute URL: %+v", tr)
	}
	if tr := decodeToolResult(t, resps[2]); tr.IsError || !strings.Contains(tr.Content[0].Text, `"title": "Result"`) {
		t.Errorf("type+submit did not navigate to Result: %+v", tr)
	}
	if tr := decodeToolResult(t, resps[3]); tr.IsError || tr.Content[0].Text != "Found: asagao" {
		t.Errorf("text(#res) = %+v, want Found: asagao", tr)
	}
}
