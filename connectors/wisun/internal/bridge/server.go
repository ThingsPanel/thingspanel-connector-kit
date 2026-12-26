package bridge

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/godbus/dbus/v5"
	"net"
	"net/http"
	"os"
	"strconv"
	"time"
)

const Service = "com.silabs.Wisun.BorderRouter"
const Object = dbus.ObjectPath("/com/silabs/Wisun/BorderRouter")

func Read(ctx context.Context, socket string) (Snapshot, error) {
	snap := Snapshot{Version: 1, Properties: map[string]Field{}}
	raw, err := (&net.Dialer{}).DialContext(ctx, "unix", socket)
	if err != nil {
		return snap, err
	}
	defer raw.Close()
	if deadline, ok := ctx.Deadline(); ok {
		_ = raw.SetDeadline(deadline)
	}
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	defer stop()
	conn, err := dbus.NewConn(raw, dbus.WithContext(ctx))
	if err != nil {
		return snap, err
	}
	defer conn.Close()
	if err = conn.Auth([]dbus.Auth{dbus.AuthExternal(strconv.Itoa(os.Geteuid()))}); err != nil {
		return snap, err
	}
	if err = conn.Hello(); err != nil {
		return snap, err
	}
	var owner string
	if err = conn.BusObject().CallWithContext(ctx, "org.freedesktop.DBus.GetNameOwner", 0, Service).Store(&owner); err != nil {
		return snap, err
	}
	obj := conn.Object(owner, Object)
	for _, name := range Names {
		var v dbus.Variant
		if err = obj.CallWithContext(ctx, "org.freedesktop.DBus.Properties.Get", dbus.FlagNoAutoStart, Service, name).Store(&v); err != nil {
			var remote dbus.Error
			if name != "Nodes" && name != "HwAddress" && name != "WisunPanId" && name != "WisunNetworkName" && errors.As(err, &remote) && remote.Name == "org.freedesktop.DBus.Error.UnknownProperty" {
				continue
			}
			return snap, err
		}
		f, e := Encode(v)
		if e != nil {
			return snap, e
		}
		snap.Properties[name] = f
	}
	return snap, nil
}
func Handler(socket, token string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path != Path || r.URL.RawQuery != "" {
			http.NotFound(w, r)
			return
		}
		if r.Method != http.MethodGet {
			w.WriteHeader(405)
			return
		}
		got := r.Header.Get("Authorization")
		want := "Bearer " + token
		if token == "" || subtle.ConstantTimeCompare([]byte(got), []byte(want)) != 1 {
			w.WriteHeader(401)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
		defer cancel()
		snap, err := Read(ctx, socket)
		if err != nil {
			http.Error(w, "wsbrd unavailable", 502)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(snap)
	})
}
