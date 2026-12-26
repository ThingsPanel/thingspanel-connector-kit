package bluez

import (
	"context"
	"fmt"
	"github.com/godbus/dbus/v5"
	"strings"
	"time"
)

const bluez = "org.bluez"

type Device struct{ ID, Name, Description string }
type Client struct{}

func (Client) Discover(ctx context.Context, adapter string, duration time.Duration) ([]Device, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, fmt.Errorf("connect system D-Bus (BlueZ required): %w", err)
	}
	defer conn.Close()
	path := dbus.ObjectPath("/org/bluez/" + adapter)
	obj := conn.Object(bluez, path)
	if err = obj.CallWithContext(ctx, bluez+".Adapter1.SetDiscoveryFilter", 0, map[string]dbus.Variant{"Transport": dbus.MakeVariant("le")}).Err; err != nil {
		return nil, err
	}
	if err = obj.CallWithContext(ctx, bluez+".Adapter1.StartDiscovery", 0).Err; err != nil {
		return nil, fmt.Errorf("start BLE discovery on %s: %w", adapter, err)
	}
	timer := time.NewTimer(duration)
	select {
	case <-ctx.Done():
		timer.Stop()
		_ = stopDiscovery(obj)
		return nil, ctx.Err()
	case <-timer.C:
	}
	if err = stopDiscovery(obj); err != nil {
		return nil, fmt.Errorf("stop BLE discovery on %s: %w", adapter, err)
	}
	managed, err := getManaged(ctx, conn)
	if err != nil {
		return nil, err
	}
	var out []Device
	for p, ifs := range managed {
		props, ok := ifs[bluez+".Device1"]
		if !ok || !strings.HasPrefix(string(p), string(path)+"/") {
			continue
		}
		addr := variantString(props, "Address")
		if addr == "" {
			continue
		}
		name := variantString(props, "Name")
		if name == "" {
			name = variantString(props, "Alias")
		}
		out = append(out, Device{ID: addr, Name: name, Description: fmt.Sprintf("BlueZ device %s", addr)})
	}
	return out, nil
}
func (Client) Read(ctx context.Context, address string, uuids []string) (map[string][]byte, error) {
	conn, err := dbus.ConnectSystemBus()
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	managed, err := getManaged(ctx, conn)
	if err != nil {
		return nil, err
	}
	var devPath dbus.ObjectPath
	for p, ifs := range managed {
		props, ok := ifs[bluez+".Device1"]
		if ok && strings.EqualFold(variantString(props, "Address"), address) {
			devPath = p
			break
		}
	}
	if devPath == "" {
		return nil, fmt.Errorf("device %s is not currently visible to BlueZ", address)
	}
	device := conn.Object(bluez, devPath)
	if err = device.CallWithContext(ctx, bluez+".Device1.Connect", 0).Err; err != nil && !strings.Contains(err.Error(), "Already Connected") {
		return nil, fmt.Errorf("connect: %w", err)
	}
	for {
		var prop dbus.Variant
		e := device.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", 0, bluez+".Device1", "ServicesResolved").Store(&prop)
		if e != nil {
			return nil, e
		}
		if ready, _ := prop.Value().(bool); ready {
			break
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	managed, err = getManaged(ctx, conn)
	if err != nil {
		return nil, err
	}
	byUUID := map[string]dbus.ObjectPath{}
	for p, ifs := range managed {
		props, ok := ifs[bluez+".GattCharacteristic1"]
		if ok && strings.HasPrefix(string(p), string(devPath)+"/") {
			byUUID[strings.ToLower(variantString(props, "UUID"))] = p
		}
	}
	out := map[string][]byte{}
	for _, uuid := range uuids {
		p, ok := byUUID[strings.ToLower(uuid)]
		if !ok {
			return nil, fmt.Errorf("GATT characteristic %s not found on %s", uuid, address)
		}
		var raw []byte
		if e := conn.Object(bluez, p).CallWithContext(ctx, bluez+".GattCharacteristic1.ReadValue", 0, map[string]dbus.Variant{}).Store(&raw); e != nil {
			return nil, fmt.Errorf("read %s: %w", uuid, e)
		}
		out[uuid] = raw
	}
	return out, nil
}
func getManaged(ctx context.Context, conn *dbus.Conn) (map[dbus.ObjectPath]map[string]map[string]dbus.Variant, error) {
	var managed map[dbus.ObjectPath]map[string]map[string]dbus.Variant
	if err := conn.Object(bluez, dbus.ObjectPath("/")).CallWithContext(ctx, "org.freedesktop.DBus.ObjectManager.GetManagedObjects", 0).Store(&managed); err != nil {
		return nil, fmt.Errorf("BlueZ ObjectManager: %w", err)
	}
	return managed, nil
}
func variantString(p map[string]dbus.Variant, k string) string {
	v, ok := p[k]
	if !ok {
		return ""
	}
	s, _ := v.Value().(string)
	return s
}

func stopDiscovery(obj dbus.BusObject) error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return obj.CallWithContext(ctx, bluez+".Adapter1.StopDiscovery", 0).Err
}
