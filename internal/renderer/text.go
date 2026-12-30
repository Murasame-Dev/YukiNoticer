package renderer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"text/template"
	"time"

	"yukinoticer/internal/db"
)

var tplVarRe = regexp.MustCompile(`\{([^{}]+)\}`)

type OrderedPair struct {
	Key   string
	Value any
}

// ParseOrderedJSONObject parses a JSON object preserving key order for default formatting.
// If the payload is not a JSON object, it wraps it under "payload".
func ParseOrderedJSONObject(raw []byte) ([]OrderedPair, map[string]any, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()

	tok, err := dec.Token()
	if err != nil {
		return nil, nil, err
	}
	delim, ok := tok.(json.Delim)
	if !ok || delim != '{' {
		var generic any
		if err := json.Unmarshal(raw, &generic); err != nil {
			return nil, nil, err
		}
		return []OrderedPair{{Key: "payload", Value: generic}}, map[string]any{"payload": generic}, nil
	}

	var pairs []OrderedPair
	m := make(map[string]any)
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return nil, nil, err
		}
		key, ok := keyTok.(string)
		if !ok {
			return nil, nil, fmt.Errorf("expected string key, got %T", keyTok)
		}
		var val any
		if err := dec.Decode(&val); err != nil {
			return nil, nil, err
		}
		pairs = append(pairs, OrderedPair{Key: key, Value: val})
		m[key] = val
	}
	if _, err := dec.Token(); err != nil && err != io.EOF {
		return nil, nil, err
	}
	return pairs, m, nil
}

func ApplyBlackwords(text string, rules []db.BlackWord) string {
	if len(rules) == 0 {
		return text
	}
	out := text
	for _, bw := range rules {
		if bw.Word == "" {
			continue
		}
		if bw.MatchType == "严格" {
			if out == bw.Word {
				out = bw.Mapped
			}
		} else {
			out = strings.ReplaceAll(out, bw.Word, bw.Mapped)
		}
	}
	return out
}

func FormatValue(v any) string {
	switch val := v.(type) {
	case nil:
		return "None"
	case string:
		return val
	case json.Number:
		return val.String()
	case bool:
		if val {
			return "True"
		}
		return "False"
	case []any, map[string]any:
		b, err := json.Marshal(val)
		if err == nil {
			return string(b)
		}
		return fmt.Sprintf("%v", val)
	default:
		return fmt.Sprintf("%v", val)
	}
}

// LookupPath resolves an exact top-level key first, then nested dot paths such as
// "repository.full_name" or "commits.0.message".
func LookupPath(data map[string]any, path string) (any, bool) {
	if data == nil || path == "" {
		return nil, false
	}
	if v, ok := data[path]; ok {
		return v, true
	}
	if !strings.Contains(path, ".") {
		return nil, false
	}
	parts := strings.Split(path, ".")
	var cur any = data
	for _, part := range parts {
		switch node := cur.(type) {
		case map[string]any:
			val, ok := node[part]
			if !ok {
				return nil, false
			}
			cur = val
		case []any:
			idx, err := strconv.Atoi(part)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, false
			}
			cur = node[idx]
		default:
			return nil, false
		}
	}
	return cur, true
}

var tplFuncs = template.FuncMap{
	"upper": strings.ToUpper,
	"lower": strings.ToLower,
	"trim":  strings.TrimSpace,
	"default": func(def, val any) any {
		if val == nil {
			return def
		}
		if s, ok := val.(string); ok && s == "" {
			return def
		}
		return val
	},
	"json": func(v any) string {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return fmt.Sprintf("%v", v)
		}
		return string(b)
	},
}

// RenderTemplateStrict supports both Go text/template syntax (when {{ and }} are present)
// and legacy {key} / {nested.path} placeholders.
func RenderTemplateStrict(tpl string, payload map[string]any, code string, msgIndex int64, dt time.Time, clientIP string, blackwords []db.BlackWord) (string, error) {
	if dt.IsZero() {
		dt = time.Now()
	}
	if clientIP == "" {
		clientIP = "Unknown"
	}
	builtins := map[string]string{
		"_code":  code,
		"_index": fmt.Sprintf("%d", msgIndex),
		"_time":  dt.Format("2006/01/02-15:04:05"),
		"_ip":    clientIP,
	}

	if strings.Contains(tpl, "{{") && strings.Contains(tpl, "}}") {
		data := make(map[string]any, len(payload)+len(builtins))
		for k, v := range payload {
			data[k] = v
		}
		for k, v := range builtins {
			data[k] = v
		}
		parsed, err := template.New("msg").Funcs(tplFuncs).Option("missingkey=zero").Parse(tpl)
		if err != nil {
			return "", fmt.Errorf("invalid Go template: %w", err)
		}
		var buf bytes.Buffer
		if err := parsed.Execute(&buf, data); err != nil {
			return "", fmt.Errorf("template execute failed: %w", err)
		}
		return ApplyBlackwords(buf.String(), blackwords), nil
	}

	out := tplVarRe.ReplaceAllStringFunc(tpl, func(match string) string {
		key := match[1 : len(match)-1]
		if v, ok := builtins[key]; ok {
			return v
		}
		if v, ok := LookupPath(payload, key); ok {
			return ApplyBlackwords(FormatValue(v), blackwords)
		}
		return ""
	})
	return out, nil
}

func RenderTemplate(tpl string, payload map[string]any, code string, msgIndex int64, dt time.Time, clientIP string, blackwords []db.BlackWord) string {
	out, err := RenderTemplateStrict(tpl, payload, code, msgIndex, dt, clientIP, blackwords)
	if err != nil {
		// Fall back to placeholder replacement when a stored template fails Go syntax parsing.
		if dt.IsZero() {
			dt = time.Now()
		}
		if clientIP == "" {
			clientIP = "Unknown"
		}
		builtins := map[string]string{
			"_code":  code,
			"_index": fmt.Sprintf("%d", msgIndex),
			"_time":  dt.Format("2006/01/02-15:04:05"),
			"_ip":    clientIP,
		}
		return tplVarRe.ReplaceAllStringFunc(tpl, func(match string) string {
			key := match[1 : len(match)-1]
			if v, ok := builtins[key]; ok {
				return v
			}
			if v, ok := LookupPath(payload, key); ok {
				return ApplyBlackwords(FormatValue(v), blackwords)
			}
			return ""
		})
	}
	return out
}

func FormatDefaultMessage(code string, pairs []OrderedPair, msgIndex int64, dt time.Time, fieldMaps map[string]string, blackwords []db.BlackWord) string {
	if dt.IsZero() {
		dt = time.Now()
	}
	serverTime := dt.Format("2006/01/02-15:04:05")

	lines := make([]string, 0, len(pairs)+3)
	lines = append(lines, fmt.Sprintf("代号 %s 发送了以下消息:", code))
	for _, p := range pairs {
		mappedKey := p.Key
		if mk, ok := fieldMaps[p.Key]; ok && mk != "" {
			mappedKey = mk
		}
		valStr := ApplyBlackwords(FormatValue(p.Value), blackwords)
		lines = append(lines, fmt.Sprintf("%s: %s\n", mappedKey, valStr))
	}
	lines = append(lines, fmt.Sprintf("编号: %d", msgIndex))
	lines = append(lines, fmt.Sprintf("接收时间(服务器侧): %s", serverTime))
	return strings.Join(lines, "\n")
}
