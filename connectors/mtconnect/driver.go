package main

import (
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxDocumentBytes = 16 << 20

type xmlNode struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Text     string     `xml:",chardata"`
	Children []xmlNode  `xml:",any"`
}

func (n xmlNode) attr(name string) string {
	for _, a := range n.Attrs {
		if a.Name.Local == name {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}
func (n xmlNode) childText(name string) string {
	for _, c := range n.Children {
		if c.XMLName.Local == name {
			return strings.TrimSpace(c.Text)
		}
	}
	return ""
}

func Schema() map[string]any {
	return map[string]any{
		"type": "object", "title": "MTConnect 接入点",
		"required": []string{"endpoint"},
		"properties": map[string]any{
			"endpoint":        map[string]any{"type": "string", "title": "MTConnect Agent 地址", "description": "HTTP(S) Agent 根地址，例如 http://agent.example:5000"},
			"username":        map[string]any{"type": "string", "title": "HTTP 用户名"},
			"password":        map[string]any{"type": "string", "title": "HTTP 密码", "format": "password"},
			"timeout_seconds": map[string]any{"type": "integer", "title": "请求超时秒数", "minimum": 1, "maximum": 120, "default": 10},
			"source_id":       map[string]any{"type": "string", "title": "接入点唯一编号", "description": "不同 Agent 使用不同值，创建绑定后保持固定"},
		},
	}
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	n, err := getDocument(ctx, cfg, "probe")
	if err != nil {
		return nil, err
	}
	var out []Device
	seen := map[string]bool{}
	var walk func(xmlNode, string)
	walk = func(n xmlNode, deviceName string) {
		if n.XMLName.Local == "Device" {
			deviceName = firstNonempty(n.attr("name"), n.attr("id"), "MTConnect device")
		}
		if n.XMLName.Local == "DataItem" {
			id := n.attr("id")
			if id != "" && !seen[id] {
				seen[id] = true
				name := firstNonempty(n.attr("name"), n.attr("type"), id)
				desc := "MTConnect " + firstNonempty(n.attr("category"), "data item")
				if unit := n.attr("units"); unit != "" {
					desc += "; units=" + unit
				}
				if sub := n.attr("subType"); sub != "" {
					desc += "; subtype=" + sub
				}
				out = append(out, Device{ID: id, Name: deviceName + " / " + name, Description: desc})
			}
		}
		for _, c := range n.Children {
			walk(c, deviceName)
		}
	}
	walk(n, "MTConnect device")
	if len(out) == 0 {
		return nil, errors.New("MTConnect probe contains no DataItem IDs")
	}
	return out, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	n, err := getDocument(ctx, cfg, "current")
	if err != nil {
		return nil, err
	}
	out := map[string]map[string]any{}
	var walk func(xmlNode)
	walk = func(n xmlNode) {
		// MTConnectStreams observations are leaf elements carrying the data item id.
		if id := n.attr("dataItemId"); id != "" {
			v := strings.TrimSpace(n.Text)
			if v != "" {
				var value any = v
				if f, e := strconv.ParseFloat(v, 64); e == nil {
					value = f
				}
				item := map[string]any{"value": value}
				if t := n.attr("timestamp"); t != "" {
					item["timestamp"] = t
				}
				if s := n.attr("sequence"); s != "" {
					item["sequence"] = s
				}
				if n.XMLName.Local == "Condition" || n.XMLName.Local == "Fault" || n.XMLName.Local == "Warning" || n.XMLName.Local == "Alarm" {
					if s := n.attr("type"); s != "" {
						item["condition_type"] = s
					}
					if s := n.attr("nativeCode"); s != "" {
						item["native_code"] = s
					}
				}
				out[id] = item
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(n)
	if len(out) == 0 {
		return nil, errors.New("MTConnect current contains no valued observations")
	}
	return out, nil
}

func getDocument(ctx context.Context, cfg map[string]any, endpoint string) (xmlNode, error) {
	base := strings.TrimSpace(value(cfg, "endpoint"))
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return xmlNode{}, errors.New("endpoint must be an absolute http(s) MTConnect Agent URL")
	}
	u.Path = strings.TrimRight(u.Path, "/") + "/" + endpoint
	u.RawQuery, u.Fragment = "", ""
	timeout := 10 * time.Second
	if raw, ok := cfg["timeout_seconds"]; ok {
		if f, yes := number(raw); yes && f >= 1 && f <= 120 {
			timeout = time.Duration(f * float64(time.Second))
		}
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, u.String(), nil)
	if err != nil {
		return xmlNode{}, fmt.Errorf("build MTConnect %s request: %w", endpoint, err)
	}
	req.Header.Set("Accept", "application/xml, text/xml")
	if user := value(cfg, "username"); user != "" {
		req.SetBasicAuth(user, value(cfg, "password"))
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return xmlNode{}, fmt.Errorf("request MTConnect /%s: %w", endpoint, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return xmlNode{}, fmt.Errorf("MTConnect /%s returned HTTP %s", endpoint, resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDocumentBytes+1))
	if err != nil {
		return xmlNode{}, fmt.Errorf("read MTConnect /%s XML: %w", endpoint, err)
	}
	if len(body) > maxDocumentBytes {
		return xmlNode{}, fmt.Errorf("MTConnect /%s XML exceeds %d bytes", endpoint, maxDocumentBytes)
	}
	var doc xmlNode
	if err := xml.Unmarshal(body, &doc); err != nil {
		return xmlNode{}, fmt.Errorf("decode MTConnect /%s XML: %w", endpoint, err)
	}
	if doc.XMLName.Local == "MTConnectError" {
		return xmlNode{}, fmt.Errorf("MTConnect /%s returned an error document", endpoint)
	}
	return doc, nil
}
func firstNonempty(values ...string) string {
	for _, s := range values {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	case float64:
		return x, true
	case string:
		f, e := strconv.ParseFloat(x, 64)
		return f, e == nil
	}
	return 0, false
}
