package main

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gopcua/opcua"
	"github.com/gopcua/opcua/ua"
)

const defaultRoboticsNamespace = "http://opcfoundation.org/UA/Robotics/"

func Schema() map[string]any {
	return map[string]any{"type": "object", "title": "OPC UA Robotics 接入点", "required": []string{"endpoint"}, "properties": map[string]any{
		"endpoint":      map[string]any{"type": "string", "title": "OPC UA endpoint", "description": "例如 opc.tcp://robot-controller:4840"},
		"username":      map[string]any{"type": "string", "title": "用户名"},
		"password":      map[string]any{"type": "string", "title": "密码", "format": "password"},
		"namespace_uri": map[string]any{"type": "string", "title": "模型命名空间 URI", "default": defaultRoboticsNamespace, "description": "留空时读取 Objects 下所有变量"},
		"browse_depth":  map[string]any{"type": "integer", "title": "最大浏览深度", "default": 12, "minimum": 1, "maximum": 64},
	}}
}

type uaConfig struct {
	endpoint, username, password, namespace string
	depth                                   int
}

func parseConfig(cfg map[string]any) (uaConfig, error) {
	var err error
	cfg, err = driverConfig(cfg)
	if err != nil {
		return uaConfig{}, err
	}
	c := uaConfig{endpoint: value(cfg, "endpoint"), username: value(cfg, "username"), password: value(cfg, "password"), namespace: value(cfg, "namespace_uri"), depth: 12}
	if c.endpoint == "" || (!strings.HasPrefix(c.endpoint, "opc.tcp://") && !strings.HasPrefix(c.endpoint, "https://")) {
		return c, fmt.Errorf("endpoint must be an opc.tcp:// or https:// URL")
	}
	if c.namespace == "" {
		c.namespace = defaultRoboticsNamespace
	}
	if d, ok := cfg["browse_depth"].(float64); ok {
		c.depth = int(d)
	}
	if d, ok := cfg["browse_depth"].(int); ok {
		c.depth = d
	}
	if c.depth < 1 || c.depth > 64 {
		return c, fmt.Errorf("browse_depth must be between 1 and 64")
	}
	return c, nil
}

func connect(ctx context.Context, c uaConfig) (*opcua.Client, error) {
	opts := []opcua.Option{opcua.SecurityPolicy(ua.SecurityPolicyURINone), opcua.SecurityMode(ua.MessageSecurityModeNone), opcua.AutoReconnect(false), opcua.RequestTimeout(8 * time.Second)}
	if c.username != "" {
		opts = append(opts, opcua.AuthUsername(c.username, c.password))
	} else {
		opts = append(opts, opcua.AuthAnonymous())
	}
	client, err := opcua.NewClient(c.endpoint, opts...)
	if err != nil {
		return nil, fmt.Errorf("create OPC UA client: %w", err)
	}
	if err := client.Connect(ctx); err != nil {
		return nil, fmt.Errorf("connect OPC UA endpoint: %w", err)
	}
	return client, nil
}

type browseItem struct{ id, name, description string }

func browseVariables(ctx context.Context, client *opcua.Client, cfg uaConfig) ([]browseItem, error) {
	root := client.Node(ua.NewNumericNodeID(0, 85)) // Objects folder
	type queued struct {
		node  *opcua.Node
		depth int
	}
	queue := []queued{{root, 0}}
	seen := map[string]bool{root.ID.String(): true}
	items := make([]browseItem, 0)
	nsIndex := uint16(0)
	if cfg.namespace != "" {
		v, err := client.Node(ua.NewNumericNodeID(0, 2255)).Value(ctx) // NamespaceArray
		if err != nil {
			return nil, fmt.Errorf("read NamespaceArray: %w", err)
		}
		if uris, ok := v.Value().([]string); ok {
			found := false
			for i, uri := range uris {
				if uri == cfg.namespace {
					nsIndex, found = uint16(i), true
					break
				}
			}
			if !found {
				return nil, fmt.Errorf("OPC UA namespace %q is not advertised by server", cfg.namespace)
			}
		}
	}
	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cur := queue[0]
		queue = queue[1:]
		if cur.depth >= cfg.depth {
			continue
		}
		children, err := cur.node.ReferencedNodes(ctx, 33, ua.BrowseDirectionForward, ua.NodeClassUnspecified, true) // HierarchicalReferences
		if err != nil {
			return nil, fmt.Errorf("browse %s: %w", cur.node.ID, err)
		}
		for _, child := range children {
			id := child.ID.String()
			if seen[id] {
				continue
			}
			seen[id] = true
			class, err := child.NodeClass(ctx)
			if err != nil {
				continue
			}
			if class == ua.NodeClassVariable && (cfg.namespace == "" || child.ID.Namespace() == nsIndex) {
				name := id
				if qn, e := child.BrowseName(ctx); e == nil && qn.Name != "" {
					name = qn.Name
				}
				desc := ""
				if d, e := child.Description(ctx); e == nil && d.Text != "" {
					desc = d.Text
				}
				items = append(items, browseItem{id: id, name: name, description: desc})
			}
			if class == ua.NodeClassObject || class == ua.NodeClassView {
				queue = append(queue, queued{child, cur.depth + 1})
			}
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].id < items[j].id })
	return items, nil
}

func Discover(ctx context.Context, cfg map[string]any) ([]Device, error) {
	c, err := parseConfig(cfg)
	if err != nil {
		return nil, err
	}
	client, err := connect(ctx, c)
	if err != nil {
		return nil, err
	}
	defer client.Close(context.Background())
	items, err := browseVariables(ctx, client, c)
	if err != nil {
		return nil, err
	}
	out := make([]Device, 0, len(items))
	for _, item := range items {
		out = append(out, Device{ID: item.id, Name: item.name, Description: item.description})
	}
	return out, nil
}

func Collect(ctx context.Context, cfg map[string]any) (map[string]map[string]any, error) {
	c, err := parseConfig(cfg)
	if err != nil {
		return nil, err
	}
	client, err := connect(ctx, c)
	if err != nil {
		return nil, err
	}
	defer client.Close(context.Background())
	items, err := browseVariables(ctx, client, c)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(items))
	for _, item := range items {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		values, e := client.Node(ua.MustParseNodeID(item.id)).Attributes(ctx, ua.AttributeIDValue)
		if e != nil || len(values) == 0 || values[0] == nil || values[0].Value == nil {
			continue
		}
		dv := values[0]
		data := map[string]any{"value": dv.Value.Value(), "node_id": item.id, "status_code": dv.Status.Error()}
		if !dv.SourceTimestamp.IsZero() {
			data["source_timestamp"] = dv.SourceTimestamp.UTC().Format(time.RFC3339Nano)
		}
		out[item.id] = data
	}
	return out, nil
}
