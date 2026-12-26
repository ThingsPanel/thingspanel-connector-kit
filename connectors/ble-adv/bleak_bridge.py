#!/usr/bin/env python3
"""Scan BLE advertisements with Bleak and emit one JSON object per address."""
import argparse
import asyncio
import json
import sys

from bleak import BleakScanner


async def scan(timeout, adapter):
    records = {}

    def on_advertisement(device, advertisement):
        manufacturer = {
            str(int(company)): bytes(payload).hex()
            for company, payload in (advertisement.manufacturer_data or {}).items()
        }
        service = {
            str(uuid): bytes(payload).hex()
            for uuid, payload in (advertisement.service_data or {}).items()
        }
        if not manufacturer and not service:
            return
        address = str(device.address).strip().lower()
        if not address:
            return
        previous = records.get(address)
        record = {
            "address": address,
            "name": advertisement.local_name or device.name or "",
            "rssi": int(advertisement.rssi),
            "manufacturer_data": manufacturer,
            "service_data": service,
        }
        # Prefer the strongest packet while retaining fields from recent packets.
        if previous:
            previous["manufacturer_data"].update(manufacturer)
            previous["service_data"].update(service)
            if record["name"]:
                previous["name"] = record["name"]
            if record["rssi"] >= previous["rssi"]:
                previous["rssi"] = record["rssi"]
        else:
            records[address] = record

    kwargs = {"detection_callback": on_advertisement, "scanning_mode": "active"}
    if adapter:
        kwargs["adapter"] = adapter
    scanner = BleakScanner(**kwargs)
    await scanner.start()
    try:
        await asyncio.sleep(timeout)
    finally:
        await scanner.stop()
    for address in sorted(records):
        print(json.dumps(records[address], separators=(",", ":")))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--timeout", type=int, required=True)
    parser.add_argument("--adapter", default="")
    args = parser.parse_args()
    try:
        asyncio.run(scan(args.timeout, args.adapter))
    except Exception as exc:
        print(f"Bleak scan error: {type(exc).__name__}: {exc}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
