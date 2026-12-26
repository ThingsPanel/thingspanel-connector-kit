#!/usr/bin/env python3
"""Publish repository-owned VDA 5050 fixtures over actual MQTT using mosquitto_pub."""
import argparse
import datetime
import json
from pathlib import Path
import shutil
import subprocess
import time


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=18884)
    parser.add_argument("--version", choices=["all", "2.0.0", "2.1.0", "3.0.0"], default="all")
    parser.add_argument("--count", type=int, default=0, help="cycles; 0 means continuous")
    parser.add_argument("--interval", type=float, default=1.0)
    parser.add_argument("--retain", action="store_true", help="lab only: retain states for late subscribers")
    args = parser.parse_args()
    if not 1 <= args.port <= 65535 or args.count < 0 or args.interval <= 0:
        parser.error("invalid port/count/interval")
    executable = shutil.which("mosquitto_pub")
    if executable is None:
        parser.error("install mosquitto clients: mosquitto_pub is required")
    versions = ["2.0.0", "2.1.0", "3.0.0"] if args.version == "all" else [args.version]
    root = Path(__file__).resolve().parent.parent / "testdata"
    fixtures = [json.loads((root / f"state-{v}.json").read_text()) for v in versions]
    cycle = 0
    while args.count == 0 or cycle < args.count:
        cycle += 1
        for message in fixtures:
            message["headerId"] = cycle
            message["timestamp"] = datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="milliseconds").replace("+00:00", "Z")
            topic = f"vda5050/v{message['version'][0]}/{message['manufacturer']}/{message['serialNumber']}/state"
            command = [executable, "-h", "127.0.0.1", "-p", str(args.port), "-q", "0", "-t", topic, "-s"]
            if args.retain:
                command.append("-r")
            subprocess.run(command, input=json.dumps(message).encode(), check=True, timeout=5)
            print(topic, flush=True)
        if args.count == 0 or cycle < args.count:
            time.sleep(args.interval)


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        pass
