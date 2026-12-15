#!/usr/bin/env python3
"""Temporary BLE-only adapter; all rendering and polling are in Go."""

from pypixelcolor import Client
import struct
import sys

# Reserve stdout for the Go protocol.
protocol = sys.stdout
sys.stdout = sys.stderr


MAX_GIF_SIZE = 4 * 1024 * 1024


def main():
    device = Client(sys.argv[1])
    device.connect()

    try:
        print("OK", file=protocol, flush=True)

        while True:
            header = sys.stdin.buffer.read(4)

            if not header:
                break

            if len(header) != 4:
                raise EOFError("short header")

            size, = struct.unpack(">I", header)

            if not 0 < size <= MAX_GIF_SIZE:
                raise ValueError("invalid GIF size")

            data = sys.stdin.buffer.read(size)

            if len(data) != size:
                raise EOFError("short GIF")

            device.send_image_hex(data.hex(), "gif", save_slot=0)
            print("OK", file=protocol, flush=True)

    finally:
        device.disconnect()


if __name__ == "__main__":
    main()
