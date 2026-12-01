#!/usr/bin/env python3
"""Prints the strings of an NSIS installer's script: the registry keys and values, file names, command lines and
messages it holds, one per line, as the installer's compiled header stores them (UTF-16 in a Unicode installer).

    python3 -I desktop/shell/scripts/nsis-strings.py <setup.exe>

It reads the file and runs nothing. It knows one layout, the one installer.nsi asks for (SetCompressor /SOLID lzma):
the first header (found at a 512-byte boundary by its signature), then one LZMA stream that starts with the header
block's size and the header block. Anything else is refused with a message, not guessed at.
"""
import lzma
import re
import struct
import sys


def header_block(data: bytes) -> bytes:
    sig = b"\xef\xbe\xad\xdeNullsoftInst"
    pos = 0
    while True:
        i = data.find(sig, pos)
        if i < 0:
            raise SystemExit("nsis-strings: no NSIS first header in the file")
        if (i - 4) % 512 == 0:
            break
        pos = i + 1
    start = i - 4
    _flags, _sig, _magic, header_len, _total = struct.unpack_from("<II12sII", data, start)
    p = start + 28
    props = data[p:p + 5]
    if props[0] >= 9 * 5 * 5:
        raise SystemExit("nsis-strings: the data is not one solid LZMA stream (SetCompressor /SOLID lzma)")
    dict_size = struct.unpack_from("<I", props, 1)[0]
    lc, rest = props[0] % 9, props[0] // 9
    lp, pb = rest % 5, rest // 5
    dec = lzma.LZMADecompressor(lzma.FORMAT_RAW, filters=[{
        "id": lzma.FILTER_LZMA1, "dict_size": dict_size, "lc": lc, "lp": lp, "pb": pb}])
    try:
        out = dec.decompress(data[p + 5:], max_length=header_len + 4)
    except lzma.LZMAError as e:
        raise SystemExit(f"nsis-strings: the data is not one solid LZMA stream: {e}")
    size = struct.unpack_from("<I", out, 0)[0]
    if size != header_len or len(out) < size + 4:
        raise SystemExit(f"nsis-strings: the header block is {len(out) - 4} bytes, the first header says {header_len}")
    return out[4:4 + size]


def main() -> None:
    if len(sys.argv) != 2:
        raise SystemExit("usage: nsis-strings.py <setup.exe>")
    block = header_block(open(sys.argv[1], "rb").read())
    for m in re.finditer(rb"(?:[\x20-\x7e]\x00){2,}", block):
        print(m.group().decode("utf-16-le"))


if __name__ == "__main__":
    main()
