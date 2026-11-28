package main

import (
	"context"
	"testing"

	sdk "github.com/thingspanel/device-connector-sdk-go"
)

func TestFrameValidate(t *testing.T) {
	if err := (Frame{DeviceNumber: "demo-001"}).Validate(); err != nil {
		t.Fatalf("valid device number rejected: %v", err)
	}
	if err := (Frame{}).Validate(); err == nil {
		t.Fatal("missing device number accepted")
	}
}

func TestListDevices(t *testing.T) {
	c := &connector{}
	resp, err := c.ListDevices(context.Background(), sdk.DeviceListRequest{Page: 1, PageSize: 10})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Total != 1 || len(resp.List) != 1 || resp.List[0].DeviceNumber != "demo-001" {
		t.Fatalf("unexpected device discovery result: %+v", resp)
	}
}

func TestFormConfig(t *testing.T) {
	c := &connector{}
	form, err := c.FormConfig(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if form.Schema["type"] != "object" || form.Schema["properties"] == nil {
		t.Fatalf("invalid form schema: %+v", form.Schema)
	}
}
