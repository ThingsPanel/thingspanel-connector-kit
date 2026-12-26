package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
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

const sepNamespace = "urn:ieee:std:2030.5:ns"
const legacySepNamespace = "http://ieee.org/2030.5"

// Schema describes a single IEEE 2030.5 server/access point. The server is
// expected to expose SEP XML resources over HTTP(S).
func Schema() map[string]any {
	return map[string]any{
		"type":     "object",
		"required": []any{"base_url"},
		"properties": map[string]any{
			"base_url":             map[string]any{"type": "string", "title": "IEEE 2030.5 服务地址", "description": "例如 https://sep.example.com/sep2"},
			"der_list_path":        map[string]any{"type": "string", "title": "DER 列表路径", "default": "/edev/1/der"},
			"username":             map[string]any{"type": "string", "title": "HTTP Basic 用户名"},
			"password":             map[string]any{"type": "string", "title": "HTTP Basic 密码", "format": "password"},
			"timeout_seconds":      map[string]any{"type": "integer", "title": "请求超时（秒）", "default": 10, "minimum": 1, "maximum": 120},
			"ca_cert_pem":          map[string]any{"type": "string", "title": "自定义 CA 证书（PEM）"},
			"client_cert_pem":      map[string]any{"type": "string", "title": "客户端证书（PEM）"},
			"client_key_pem":       map[string]any{"type": "string", "title": "客户端私钥（PEM）", "format": "password"},
			"insecure_skip_verify": map[string]any{"type": "boolean", "title": "跳过 TLS 服务端证书校验", "default": false},
		},
	}
}

// Discover reads a SEP DERList and returns one stable device for each DER.
func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	client, listURL, err := endpoint(ctx, cfg)
	if err != nil {
		return nil, err
	}
	root, err := getXML(ctx, client, listURL, cfg)
	if err != nil {
		return nil, fmt.Errorf("read DERList: %w", err)
	}
	if root.XMLName.Local != "DERList" {
		return nil, fmt.Errorf("expected DERList resource, got %s", root.XMLName.Local)
	}
	var devices []Device
	seen := map[string]bool{}
	for _, n := range descendants(root, "DER") {
		href := attr(n, "href")
		if href == "" {
			continue
		}
		id := firstNonempty(childText(n, "mRID"), href)
		if seen[id] {
			return nil, fmt.Errorf("duplicate DER identifier %q", id)
		}
		seen[id] = true
		name := firstNonempty(childText(n, "description"), childText(n, "mRID"), id)
		devices = append(devices, Device{ID: id, Name: name, Description: "IEEE 2030.5 DER"})
	}
	return devices, nil
}

// Collect discovers current DER status links then GETs each SEP DERStatus XML
// resource. Returned map keys are the same stable IDs Discover returns.
func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	client, listURL, err := endpoint(ctx, cfg)
	if err != nil {
		return nil, err
	}
	root, err := getXML(ctx, client, listURL, cfg)
	if err != nil {
		return nil, fmt.Errorf("read DERList: %w", err)
	}
	if root.XMLName.Local != "DERList" {
		return nil, fmt.Errorf("expected DERList resource, got %s", root.XMLName.Local)
	}
	out := make(map[string]map[string]any)
	for _, der := range descendants(root, "DER") {
		href := attr(der, "href")
		if href == "" {
			continue
		}
		id := firstNonempty(childText(der, "mRID"), href)
		statusHref := ""
		for _, link := range descendants(der, "DERStatusLink") {
			statusHref = attr(link, "href")
			if statusHref != "" {
				break
			}
		}
		if statusHref == "" {
			derXML, getErr := getXML(ctx, client, resolveResource(listURL, href), cfg)
			if getErr != nil {
				return nil, fmt.Errorf("read DER %q: %w", id, getErr)
			}
			for _, link := range descendants(derXML, "DERStatusLink") {
				statusHref = attr(link, "href")
				if statusHref != "" {
					break
				}
			}
		}
		if statusHref == "" {
			continue
		}
		statusURL := resolveResource(listURL, statusHref)
		status, getErr := getXML(ctx, client, statusURL, cfg)
		if getErr != nil {
			return nil, fmt.Errorf("read DERStatus %q: %w", id, getErr)
		}
		if status.XMLName.Local != "DERStatus" {
			return nil, fmt.Errorf("DER %q status link returned %s, expected DERStatus", id, status.XMLName.Local)
		}
		values := map[string]any{}
		for _, name := range []string{"readingTime", "alarmStatus", "genConnectStatus", "inverterStatus"} {
			if v, ok := statusValue(status, name); ok {
				values[name] = v
			}
		}
		// Preserve the IEEE resource timestamp and recognized numeric status fields.
		if len(values) > 0 {
			out[id] = values
		}
	}
	return out, nil
}

type xmlNode struct {
	XMLName  xml.Name
	Attrs    []xml.Attr `xml:",any,attr"`
	Text     string     `xml:",chardata"`
	Children []xmlNode  `xml:",any"`
}

func endpoint(ctx context.Context, cfg map[string]any) (*http.Client, *url.URL, error) {
	raw := strings.TrimSpace(value(cfg, "base_url"))
	if raw == "" {
		return nil, nil, errors.New("base_url is required")
	}
	base, err := url.Parse(raw)
	if err != nil || (base.Scheme != "http" && base.Scheme != "https") || base.Host == "" {
		return nil, nil, fmt.Errorf("base_url must be an absolute http(s) URL")
	}
	path := value(cfg, "der_list_path")
	if path == "" {
		path = "/edev/1/der"
	}
	listURL, err := url.Parse(path)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid der_list_path: %w", err)
	}
	listURL = base.ResolveReference(listURL)
	timeout := 10 * time.Second
	if n, ok := numeric(cfg["timeout_seconds"]); ok && n >= 1 && n <= 120 {
		timeout = time.Duration(n) * time.Second
	}
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if rawCA := strings.TrimSpace(value(cfg, "ca_cert_pem")); rawCA != "" {
		pool, e := x509.SystemCertPool()
		if e != nil || pool == nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM([]byte(rawCA)) {
			return nil, nil, errors.New("ca_cert_pem contains no valid certificate")
		}
		tlsConfig.RootCAs = pool
	}
	certPEM, keyPEM := value(cfg, "client_cert_pem"), value(cfg, "client_key_pem")
	if certPEM != "" || keyPEM != "" {
		cert, e := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
		if e != nil {
			return nil, nil, fmt.Errorf("invalid client certificate/key: %w", e)
		}
		tlsConfig.Certificates = []tls.Certificate{cert}
	}
	if b, ok := cfg["insecure_skip_verify"].(bool); ok {
		tlsConfig.InsecureSkipVerify = b
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = tlsConfig
	client := &http.Client{Timeout: timeout, Transport: transport}
	return client, listURL, nil
}

func getXML(ctx context.Context, client *http.Client, target *url.URL, cfg map[string]any) (*xmlNode, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/sep+xml, application/xml, text/xml")
	if u := value(cfg, "username"); u != "" {
		req.SetBasicAuth(u, value(cfg, "password"))
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, target.Redacted())
	}
	dec := xml.NewDecoder(io.LimitReader(resp.Body, 4<<20))
	var root xmlNode
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("decode SEP XML: %w", err)
	}
	if root.XMLName.Space != "" && root.XMLName.Space != sepNamespace && root.XMLName.Space != legacySepNamespace {
		return nil, fmt.Errorf("unexpected XML namespace %q", root.XMLName.Space)
	}
	return &root, nil
}

func descendants(n *xmlNode, local string) []*xmlNode {
	var out []*xmlNode
	for i := range n.Children {
		c := &n.Children[i]
		if c.XMLName.Local == local {
			out = append(out, c)
		}
		out = append(out, descendants(c, local)...)
	}
	return out
}
func attr(n *xmlNode, name string) string {
	for _, a := range n.Attrs {
		if a.Name.Local == name {
			return strings.TrimSpace(a.Value)
		}
	}
	return ""
}
func childText(n *xmlNode, name string) string {
	for i := range n.Children {
		if n.Children[i].XMLName.Local == name {
			return strings.TrimSpace(n.Children[i].Text)
		}
	}
	return ""
}
func resolveResource(base *url.URL, href string) *url.URL {
	ref, err := url.Parse(href)
	if err != nil {
		return base
	}
	return base.ResolveReference(ref)
}
func firstNonempty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}
func statusValue(root *xmlNode, name string) (any, bool) {
	for _, n := range descendants(root, name) {
		if n.XMLName.Local == "readingTime" || len(n.Children) == 0 {
			if v, err := strconv.ParseInt(strings.TrimSpace(n.Text), 10, 64); err == nil {
				return v, true
			}
			if s := strings.TrimSpace(n.Text); s != "" {
				return s, true
			}
		}
		if v := childText(n, "value"); v != "" {
			if num, err := strconv.ParseInt(v, 10, 64); err == nil {
				return num, true
			}
			return v, true
		}
	}
	return nil, false
}
func numeric(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		return int64(n), n == float64(int64(n))
	case string:
		x, e := strconv.ParseInt(strings.TrimSpace(n), 10, 64)
		return x, e == nil
	}
	return 0, false
}
