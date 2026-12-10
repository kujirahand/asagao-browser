package mcpcmd

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/kujirahand/asagao-browser/internal/browser"
	"github.com/kujirahand/asagao-browser/internal/driver"
	"github.com/kujirahand/asagao-browser/internal/scripting"
	"github.com/kujirahand/asagao-browser/internal/svgout"
)

func (s *server) tools() []mcpTool {
	return []mcpTool{
		{
			Name:        "navigate",
			Description: "Load a URL in the headless browser tab and wait for scripts to settle. Accepts http:// and https:// URLs (local files only when started with -allow-file).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"url": map[string]any{
						"type":        "string",
						"description": "The URL to navigate to.",
					},
				},
				"required": []string{"url"},
			},
		},
		{
			Name:        "back",
			Description: "Go back one entry in the browser tab's navigation history.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "forward",
			Description: "Go forward one entry in the browser tab's navigation history.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "reload",
			Description: "Reload the current page, bypassing the HTTP cache.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "click",
			Description: "Click an element matching a CSS selector, dispatching click events and following any link navigation or form submission.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector": map[string]any{
						"type":        "string",
						"description": "CSS selector identifying the element to click.",
					},
					"index": map[string]any{
						"type":        "integer",
						"description": "Zero-based index when multiple elements match (default: 0).",
						"minimum":     0,
					},
				},
				"required": []string{"selector"},
			},
		},
		{
			Name:        "type",
			Description: "Type text into a text input or textarea matching a CSS selector. Can optionally clear existing text first and/or press Enter to submit the enclosing form.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector": map[string]any{
						"type":        "string",
						"description": "CSS selector identifying the input or textarea.",
					},
					"text": map[string]any{
						"type":        "string",
						"description": "Text to type into the control.",
					},
					"clear": map[string]any{
						"type":        "boolean",
						"description": "Clear the existing value before typing (default: false).",
					},
					"submit": map[string]any{
						"type":        "boolean",
						"description": "Press Enter after typing to submit the enclosing form (default: false).",
					},
					"index": map[string]any{
						"type":        "integer",
						"description": "Zero-based index when multiple elements match (default: 0).",
						"minimum":     0,
					},
				},
				"required": []string{"selector", "text"},
			},
		},
		{
			Name:        "query",
			Description: "Find elements matching a CSS selector on the current page and return their tag, attributes, text, outer HTML, source line, DOM path, and layout coordinates (BoxGeometry border box: page, x, y, width, height in points).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector": map[string]any{
						"type":        "string",
						"description": "CSS selector to match elements.",
					},
					"limit": map[string]any{
						"type":        "integer",
						"description": "Maximum number of matched elements to include (0 or omitted returns all matches).",
						"minimum":     0,
					},
				},
				"required": []string{"selector"},
			},
		},
		{
			Name:        "screenshot",
			Description: "Render the current page as a PNG image (returned as MCP image content) or an SVG document (returned as text).",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"format": map[string]any{
						"type":        "string",
						"enum":        []string{"png", "svg"},
						"description": "Output format: png (default) or svg.",
					},
					"scale": map[string]any{
						"type":        "number",
						"description": "PNG scale relative to 72-dpi points (default: 2, max: 8). Ignored for svg.",
					},
					"svg_text": map[string]any{
						"type":        "string",
						"enum":        []string{svgout.TextModeText, svgout.TextModeOutline},
						"description": "How SVG writes text: text (default, <text> elements) or outline (glyph paths). Ignored for png.",
					},
					"debug": map[string]any{
						"type":        "boolean",
						"description": "Wrap SVG items in <g data-item-index data-item-type data-node-path> debug attributes (default: false). Ignored for png.",
					},
				},
			},
		},
		{
			Name:        "text",
			Description: "Extract visible text from the current page body, or from the first element matching an optional CSS selector.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"selector": map[string]any{
						"type":        "string",
						"description": "Optional CSS selector to scope text extraction.",
					},
				},
			},
		},
		{
			Name:        "markdown",
			Description: "Convert the current page body to GitHub-flavored Markdown (headings, lists, tables, links, images, code blocks), respecting CSS visibility.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "page_source",
			Description: "Return the current document's serialized DOM HTML (after scripts have run).",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "structured",
			Description: "Extract structured metadata from the current page (title, lang, description, canonical URL, Open Graph, Twitter cards, links, JSON-LD) as JSON.",
			InputSchema: map[string]any{
				"type":       "object",
				"properties": map[string]any{},
			},
		},
		{
			Name:        "evaluate",
			Description: "Evaluate a JavaScript expression or function body (may use return) in the current page and return the JSON result. Requires a JavaScript-enabled build.",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"script": map[string]any{
						"type":        "string",
						"description": "JavaScript expression or function body to run in the page.",
					},
				},
				"required": []string{"script"},
			},
		},
	}
}

func (s *server) handleToolCall(raw json.RawMessage) (any, *rpcError) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := decodeParams(raw, &p); err != nil {
		return nil, err
	}
	if p.Name == "" {
		return nil, newRPCError(codeInvalidParams, "missing tool name")
	}

	switch p.Name {
	case "navigate":
		return s.toolNavigate(p.Arguments), nil
	case "back":
		return s.toolBack(), nil
	case "forward":
		return s.toolForward(), nil
	case "reload":
		return s.toolReload(), nil
	case "click":
		return s.toolClick(p.Arguments), nil
	case "type":
		return s.toolType(p.Arguments), nil
	case "query":
		return s.toolQuery(p.Arguments), nil
	case "screenshot":
		return s.toolScreenshot(p.Arguments), nil
	case "text":
		return s.toolText(p.Arguments), nil
	case "markdown":
		return s.toolMarkdown(), nil
	case "page_source":
		return s.toolPageSource(), nil
	case "structured":
		return s.toolStructured(), nil
	case "evaluate":
		return s.toolEvaluate(p.Arguments), nil
	default:
		return nil, newRPCError(codeInvalidParams, "unknown tool: %s", p.Name)
	}
}

func decodeToolArgs(raw json.RawMessage, dst any) error {
	if len(raw) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return nil
	}
	return json.Unmarshal(raw, dst)
}

func encodeJSONText(v any) mcpToolResult {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return errorResult("failed to encode JSON: %v", err)
	}
	return textResult(strings.TrimRight(buf.String(), "\n"))
}

func (s *server) toolNavigate(raw json.RawMessage) mcpToolResult {
	var args struct {
		URL string `json:"url"`
	}
	if err := decodeToolArgs(raw, &args); err != nil {
		return errorResult("invalid arguments: %v", err)
	}
	target := strings.TrimSpace(args.URL)
	if target == "" {
		return errorResult("url is required")
	}
	lower := strings.ToLower(target)
	isHTTP := strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
	if !isHTTP && !s.allowFile {
		return errorResult("unsupported URL %q: only http:// and https:// are allowed (start with -allow-file to allow local files)", target)
	}
	if err := s.drv.Get(target); err != nil {
		return errorResult("%v", err)
	}
	return encodeJSONText(map[string]any{
		"url":   s.drv.CurrentURL(),
		"title": s.drv.Title(),
	})
}

func (s *server) toolBack() mcpToolResult {
	if err := s.drv.Back(); err != nil {
		return errorResult("%v", err)
	}
	return encodeJSONText(map[string]any{
		"url":   s.drv.CurrentURL(),
		"title": s.drv.Title(),
	})
}

func (s *server) toolForward() mcpToolResult {
	if err := s.drv.Forward(); err != nil {
		return errorResult("%v", err)
	}
	return encodeJSONText(map[string]any{
		"url":   s.drv.CurrentURL(),
		"title": s.drv.Title(),
	})
}

func (s *server) toolReload() mcpToolResult {
	if err := s.drv.Refresh(); err != nil {
		return errorResult("%v", err)
	}
	return encodeJSONText(map[string]any{
		"url":   s.drv.CurrentURL(),
		"title": s.drv.Title(),
	})
}

func (s *server) findByIndex(selector string, index int) (*driver.Element, error) {
	if strings.TrimSpace(selector) == "" {
		return nil, fmt.Errorf("selector is required")
	}
	if index < 0 {
		return nil, fmt.Errorf("index must be >= 0 (got %d)", index)
	}
	els, err := s.drv.FindElements(driver.CSS(selector))
	if err != nil {
		return nil, err
	}
	if len(els) == 0 {
		return nil, fmt.Errorf("NoSuchElementError: no element found matching %q", selector)
	}
	if index >= len(els) {
		return nil, fmt.Errorf("index %d out of range: selector %q matched %d element(s)", index, selector, len(els))
	}
	return els[index], nil
}

func (s *server) toolClick(raw json.RawMessage) mcpToolResult {
	var args struct {
		Selector string `json:"selector"`
		Index    int    `json:"index"`
	}
	if err := decodeToolArgs(raw, &args); err != nil {
		return errorResult("invalid arguments: %v", err)
	}
	el, err := s.findByIndex(args.Selector, args.Index)
	if err != nil {
		return errorResult("%v", err)
	}
	if err := el.Click(); err != nil {
		return errorResult("%v", err)
	}
	return encodeJSONText(map[string]any{
		"clicked": true,
		"url":     s.drv.CurrentURL(),
		"title":   s.drv.Title(),
	})
}

func (s *server) toolType(raw json.RawMessage) mcpToolResult {
	var args struct {
		Selector string `json:"selector"`
		Text     string `json:"text"`
		Clear    bool   `json:"clear"`
		Submit   bool   `json:"submit"`
		Index    int    `json:"index"`
	}
	if err := decodeToolArgs(raw, &args); err != nil {
		return errorResult("invalid arguments: %v", err)
	}
	el, err := s.findByIndex(args.Selector, args.Index)
	if err != nil {
		return errorResult("%v", err)
	}
	if !s.allowFile {
		tag, err := el.TagName()
		if err != nil {
			return errorResult("%v", err)
		}
		if tag == "input" {
			if typ, ok, err := el.Attribute("type"); err == nil && ok && strings.EqualFold(strings.TrimSpace(typ), "file") {
				return errorResult("typing a path into <input type=\"file\"> is disabled (start with -allow-file to allow local file uploads)")
			}
		}
	}
	if args.Clear {
		if err := el.Clear(); err != nil {
			return errorResult("%v", err)
		}
	}
	keys := args.Text
	if args.Submit {
		keys += driver.EnterKey
	}
	if err := el.SendKeys(keys); err != nil {
		return errorResult("%v", err)
	}
	return encodeJSONText(map[string]any{
		"typed": true,
		"url":   s.drv.CurrentURL(),
		"title": s.drv.Title(),
	})
}

func (s *server) toolQuery(raw json.RawMessage) mcpToolResult {
	var args struct {
		Selector string `json:"selector"`
		Limit    int    `json:"limit"`
	}
	if err := decodeToolArgs(raw, &args); err != nil {
		return errorResult("invalid arguments: %v", err)
	}
	if strings.TrimSpace(args.Selector) == "" {
		return errorResult("selector is required")
	}
	if args.Limit < 0 {
		return errorResult("limit must be >= 0 (got %d)", args.Limit)
	}
	matches, err := s.drv.Tab().Query(args.Selector)
	if err != nil {
		return errorResult("%v", err)
	}
	total := len(matches)
	if args.Limit > 0 && len(matches) > args.Limit {
		matches = matches[:args.Limit]
	}
	if matches == nil {
		matches = []browser.QueryMatch{}
	}
	return encodeJSONText(map[string]any{
		"selector": args.Selector,
		"url":      s.drv.CurrentURL(),
		"count":    len(matches),
		"total":    total,
		"matches":  matches,
	})
}

func (s *server) toolScreenshot(raw json.RawMessage) mcpToolResult {
	var args struct {
		Format  string  `json:"format"`
		Scale   float64 `json:"scale"`
		SVGText string  `json:"svg_text"`
		Debug   bool    `json:"debug"`
	}
	if err := decodeToolArgs(raw, &args); err != nil {
		return errorResult("invalid arguments: %v", err)
	}
	format := strings.ToLower(strings.TrimSpace(args.Format))
	if format == "" {
		format = "png"
	}
	switch format {
	case "png":
		scale := args.Scale
		if scale == 0 {
			scale = 2
		}
		if scale < 0 || scale > 8 {
			return errorResult("scale must be between 0 and 8 (got %v)", scale)
		}
		pngBytes, err := s.drv.Tab().ScreenshotPNGScale(scale)
		if err != nil {
			return errorResult("%v", err)
		}
		return imageResult(base64.StdEncoding.EncodeToString(pngBytes), "image/png")
	case "svg":
		svgText := strings.TrimSpace(args.SVGText)
		if svgText == "" {
			svgText = svgout.TextModeText
		}
		if svgText != svgout.TextModeText && svgText != svgout.TextModeOutline {
			return errorResult("svg_text must be %q or %q (got %q)", svgout.TextModeText, svgout.TextModeOutline, svgText)
		}
		svgBytes, err := s.drv.Tab().ScreenshotSVG(svgout.Options{
			TextMode: svgText,
			Debug:    args.Debug,
		})
		if err != nil {
			return errorResult("%v", err)
		}
		return textResult(string(svgBytes))
	default:
		return errorResult("unsupported format %q: want \"png\" or \"svg\"", format)
	}
}

func (s *server) toolText(raw json.RawMessage) mcpToolResult {
	var args struct {
		Selector string `json:"selector"`
	}
	if err := decodeToolArgs(raw, &args); err != nil {
		return errorResult("invalid arguments: %v", err)
	}
	txt, err := s.drv.Tab().Text(args.Selector)
	if err != nil {
		return errorResult("%v", err)
	}
	return textResult(txt)
}

func (s *server) toolMarkdown() mcpToolResult {
	md, err := s.drv.Tab().Markdown()
	if err != nil {
		return errorResult("%v", err)
	}
	return textResult(md)
}

func (s *server) toolPageSource() mcpToolResult {
	if s.drv.Tab().Doc() == nil {
		return errorResult("browser: no page loaded")
	}
	return textResult(s.drv.PageSource())
}

func (s *server) toolStructured() mcpToolResult {
	meta, err := s.drv.Tab().Structured()
	if err != nil {
		return errorResult("%v", err)
	}
	return encodeJSONText(meta)
}

func (s *server) toolEvaluate(raw json.RawMessage) mcpToolResult {
	var args struct {
		Script string `json:"script"`
	}
	if err := decodeToolArgs(raw, &args); err != nil {
		return errorResult("invalid arguments: %v", err)
	}
	if strings.TrimSpace(args.Script) == "" {
		return errorResult("script is required")
	}
	if !scripting.New().Enabled() {
		return errorResult("JavaScript is not enabled in this build (build with -tags asagao_js)")
	}
	wrapped, err := wrapEvalScript(args.Script)
	if err != nil {
		return errorResult("%v", err)
	}
	val, err := s.drv.ExecuteScript(wrapped)
	if err != nil {
		return errorResult("%v", err)
	}
	if val == nil {
		return textResult("null")
	}
	return encodeJSONText(sanitizeEvalValue(val))
}

// wrapEvalScript builds a function body for driver.ExecuteScript that accepts
// either a bare JavaScript expression (e.g. "document.title") or a function
// body using return (e.g. "const x = 1; return x + 2;").
func wrapEvalScript(src string) (string, error) {
	trimmed := strings.TrimSpace(src)
	expr := strings.TrimSuffix(trimmed, ";")
	exprJSON, err := json.Marshal(expr)
	if err != nil {
		return "", err
	}
	srcJSON, err := json.Marshal(src)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(
		"var __fn;\n"+
			"try { __fn = new Function(\"return (\\n\" + %s + \"\\n)\"); } catch (e) {}\n"+
			"if (__fn) return __fn();\n"+
			"__fn = new Function(%s);\n"+
			"return __fn();",
		string(exprJSON), string(srcJSON),
	), nil
}

// sanitizeEvalValue converts *driver.Element values (whose fields are
// unexported) into readable JSON maps before encoding.
func sanitizeEvalValue(v any) any {
	switch x := v.(type) {
	case *driver.Element:
		if x == nil {
			return nil
		}
		m := map[string]any{}
		if tag, err := x.TagName(); err == nil {
			m["tag"] = tag
		}
		if id, ok, err := x.Attribute("id"); err == nil && ok && id != "" {
			m["id"] = id
		}
		if cls, ok, err := x.Attribute("class"); err == nil && ok && cls != "" {
			m["class"] = cls
		}
		if txt, err := x.Text(); err == nil {
			m["text"] = txt
		}
		return m
	case []any:
		out := make([]any, len(x))
		for i, el := range x {
			out[i] = sanitizeEvalValue(el)
		}
		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			out[k] = sanitizeEvalValue(val)
		}
		return out
	default:
		return v
	}
}
