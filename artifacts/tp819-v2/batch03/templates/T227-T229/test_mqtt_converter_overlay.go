package main

import (
	"bytes"
	"testing"
)

func TestTP819TeslaMateStockConverterLimitation(t *testing.T) {
	raw := []byte("52.5")
	got := PubPayloadRewriting("teslamate/lab/cars/7/usable_battery_level", raw)
	if !bytes.Equal(got, raw) {
		t.Fatal("unexpected change to current stock format")
	}
	t.Log("Stock converter forwards unhandled scalar unmodified and hook lacks retained/source-time context; cannot call it native template acceptance")
}
