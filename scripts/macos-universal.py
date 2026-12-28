#!/usr/bin/env python3
"""Joins Mach-O binaries for different processors into one universal binary,
like Apple's lipo, so one Mac download works on Apple silicon and Intel.

    scripts/macos-universal.py OUT IN_ARM64 IN_AMD64
"""
import struct, sys

def main():
    out, ins = sys.argv[1], sys.argv[2:]
    slices = []
    for path in ins:
        data = open(path, "rb").read()
        magic, cputype, cpusubtype = struct.unpack("<III", data[:12])
        if magic != 0xFEEDFACF:
            sys.exit(f"{path} isn't a 64-bit Mach-O binary")
        slices.append((cputype, cpusubtype, data))
    align = 14  # 16 KB, the page size on Apple silicon
    offset = 4096
    header = struct.pack(">II", 0xCAFEBABE, len(slices))
    body, entries = b"", b""
    for cputype, cpusubtype, data in slices:
        offset = (offset + (1 << align) - 1) & ~((1 << align) - 1)
        entries += struct.pack(">IIIII", cputype, cpusubtype & 0x00FFFFFF, offset, len(data), align)
        body += b"\0" * (offset - 4096 - len(body)) + data
        offset += len(data)
    blob = header + entries
    open(out, "wb").write(blob + b"\0" * (4096 - len(blob)) + body)

main()
