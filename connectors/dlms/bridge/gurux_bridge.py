# SPDX-License-Identifier: GPL-2.0-only
"""Read-only Gurux DLMS/COSEM LN over TCP WRAPPER subprocess bridge.

Wire protocol is DLMS, not JSON. JSON on stdin/stdout is private local IPC with
the Go driver. No serial ports, writes, ACTION, HLS, or ciphering are supported.
"""

import importlib.metadata
import json
import math
import socket
import struct
import sys

PINNED_VERSION = "1.0.191"
MAX_BLOCKS = 256
MAX_RESPONSE_BYTES = 1024 * 1024


class TransportError(Exception):
    pass


class ValueErrorDLMS(Exception):
    pass


def load_gurux():
    if importlib.metadata.version("gurux-dlms") != PINNED_VERSION:
        raise ImportError("unsupported Gurux version")
    # Lazy imports allow --self-check to give a consistent dependency exit code.
    from gurux_dlms import GXByteBuffer, GXDLMSClient, GXReplyData
    from gurux_dlms.enums import Authentication, Conformance, InterfaceType
    from gurux_dlms.objects import GXDLMSData, GXDLMSRegister

    return (GXByteBuffer, GXDLMSClient, GXReplyData, Authentication,
            Conformance, InterfaceType, GXDLMSData, GXDLMSRegister)


class Reader:
    def __init__(self, cfg, api):
        (self.Buffer, Client, self.Reply, Auth, Conf, Interface,
         self.Data, self.Register) = api
        auth = Auth.LOW if cfg["authentication"] == "low" else Auth.NONE
        password = cfg.get("password", "").encode("utf-8") or None
        self.client = Client(True, cfg["client_address"], cfg["server_address"],
                             auth, password, Interface.WRAPPER)
        # Only GET and its block transfer are requested in AARQ.
        self.client.proposedConformance = Conf.GET | Conf.BLOCK_TRANSFER_WITH_GET_OR_READ
        self.cfg = cfg
        self.socket = None
        self.response_bytes = 0

    def exact(self, count):
        chunks = bytearray()
        while len(chunks) < count:
            data = self.socket.recv(count - len(chunks))
            if not data:
                raise TransportError("truncated WRAPPER frame")
            chunks.extend(data)
        return chunks

    def exchange(self, packet, reply):
        self.socket.sendall(packet)
        # One complete WRAPPER APDU per packet. Unsolicited notifications are
        # outside this bridge's scope, rather than silently reported as reads.
        header = self.exact(8)
        version, source, target, length = struct.unpack("!HHHH", header)
        if (version != 1 or source != self.cfg["server_address"]
                or target != self.cfg["client_address"] or length == 0):
            raise TransportError("invalid WRAPPER header")
        self.response_bytes += length
        if self.response_bytes > MAX_RESPONSE_BYTES:
            raise TransportError("response size limit")
        frame = header + self.exact(length)
        if not self.client.getData(self.Buffer(frame), reply):
            raise TransportError("incomplete or unsupported DLMS response")
        if reply.error:
            raise RuntimeError("DLMS access error")

    def request(self, packets):
        reply = self.Reply()
        if not packets:
            raise TransportError("empty DLMS request")
        if isinstance(packets, (bytes, bytearray)):
            packets = [packets]
        for packet in packets:
            self.exchange(packet, reply)
        blocks = 0
        while reply.isMoreData():
            blocks += 1
            if blocks > MAX_BLOCKS:
                raise TransportError("block transfer limit")
            self.exchange(self.client.receiverReady(reply.moreData), reply)
        return reply

    def read(self, obj, attribute):
        reply = self.request(self.client.read(obj, attribute))
        return self.client.updateValue(obj, attribute, reply.value)

    def run(self, mode):
        cfg = self.cfg
        self.socket = socket.create_connection((cfg["host"], cfg["port"]),
                                               timeout=cfg["timeout_ms"] / 1000)
        try:
            aare = self.request(self.client.aarqRequest())
            self.client.parseAareResponse(aare.data)
            serial = self.read(self.Data(cfg["serial_obis"]), 2)
            if isinstance(serial, (bytes, bytearray)):
                serial = bytes(serial)
            elif isinstance(serial, str):
                serial = serial.encode("utf-8")
            elif isinstance(serial, int) and not isinstance(serial, bool):
                serial = str(serial).encode("ascii")
            else:
                raise ValueErrorDLMS("unsupported meter identity")
            if not serial or len(serial) > 128:
                raise ValueErrorDLMS("invalid meter identity length")
            values = {}
            if mode == "collect":
                for point in cfg["points"]:
                    if point["class_id"] == 3:
                        obj = self.Register(point["obis"])
                        self.read(obj, 3)  # scaler/unit before value, every session
                    else:
                        obj = self.Data(point["obis"])
                    values[point["key"]] = scalar(self.read(obj, 2))
            return {"version": 1, "serial_hex": serial.hex(), "values": values}
        finally:
            # A release failure must not mask a read/association error. Closing
            # TCP is mandatory even if the peer does not implement RLRE.
            try:
                self.socket.settimeout(min(0.25, cfg["timeout_ms"] / 1000))
                packets = self.client.releaseRequest()
                if packets:
                    self.request(packets)
            except Exception:
                pass
            self.socket.close()


def scalar(value):
    if isinstance(value, (bytes, bytearray)):
        if len(value) > 2048:
            raise ValueErrorDLMS("octet-string too large")
        return "hex:" + bytes(value).hex()
    if isinstance(value, str) and len(value.encode("utf-8")) <= 4096:
        return value
    if type(value) is bool:
        return value
    if isinstance(value, int):
        # Exact integers survive Go's json.Number decoder and JSON forwarding.
        if -(2 ** 63) <= value <= 2 ** 64 - 1:
            return int(value)
    if isinstance(value, float) and math.isfinite(value):
        return float(value)
    raise ValueErrorDLMS("null/array/structure/date or unsupported scalar")


def main():
    try:
        api = load_gurux()
    except (ImportError, importlib.metadata.PackageNotFoundError):
        return 20
    if sys.argv[1:] == ["--self-check"]:
        print("gurux-dlms==" + PINNED_VERSION + " ready (LN TCP WRAPPER)")
        return 0
    try:
        request = json.load(sys.stdin)
        if request["version"] != 1 or request["mode"] not in ("discover", "collect"):
            return 24
        if request["authentication"] not in ("none", "low"):
            return 24
        result = Reader(request, api).run(request["mode"])
        print(json.dumps(result, allow_nan=False, separators=(",", ":")))
        return 0
    except ValueErrorDLMS:
        return 23
    except (OSError, TransportError):
        return 22
    except Exception:
        # No raw exception messages: they can contain meter credentials/data.
        return 21


if __name__ == "__main__":
    sys.exit(main())
