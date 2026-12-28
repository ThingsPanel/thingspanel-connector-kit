package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestTP819T181HTMLRejected(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html><script>var syntheticPower = 123;</script></html>"))
	}))
	defer s.Close()
	c := validated(t, base(s.URL))
	out, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
	if e == nil || len(out) != 0 || !strings.Contains(e.Error(), "invalid JSON") {
		t.Fatalf("HTML accepted: %v %v", out, e)
	}
}
func TestTP819T184TypedSelectionMissing(t *testing.T) {
	// Synthetic nested two records; generic pointer works but neither uniquely filters class nor verifies identity.
	bodies := []string{
		`{"result":{"items":[{"class":"location","power":50},{"class":"other","power":99}]}}`,
		`{"result":{"items":[{"class":"other","power":99},{"class":"location","power":50}]}}`,
	}
	for i, b := range bodies {
		s := serveJSON(b)
		c := base(s.URL)
		c.Fields = []fieldConfig{{Key: "power", Path: "/result/items/0/power", Unit: "W"}}
		c = validated(t, c)
		out, e := poll(context.Background(), c, makeHTTPClient(c), time.Now())
		s.Close()
		if e != nil || len(out) != 1 || out[0].Err != nil {
			t.Fatalf("fixture failure %v %v", e, out)
		}
		want := []float64{50, 99}[i]
		if out[0].Values["power"] != want {
			t.Fatalf("wrong proof output %v", out)
		}
	}
	t.Log("fixed-index source reorder silently returns different class; must add unique typed selection and complete owner-authorized schema before deploy")
}
