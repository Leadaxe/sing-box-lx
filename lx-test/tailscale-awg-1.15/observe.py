import json
import socket
import struct

with socket.socket(socket.AF_PACKET, socket.SOCK_RAW, socket.htons(3)) as sock:
    sock.bind(('labhost', 0))
    for _ in range(100000):
        data = sock.recv(16384)
        if data[12:14] != b'\x08\x00' or len(data) < 42 or data[23] != 17:
            continue
        start = 14 + (data[14] & 15) * 4
        sport, dport, length, _ = struct.unpack_from('!HHHH', data, start)
        if 3478 in (sport, dport):
            continue
        if sport not in [41641, 41642] and dport not in [41641, 41642]:
            continue
        payload = data[start + 8:]
        if not payload.startswith(b'TS'):
            print(json.dumps({'source': sport, 'destination': dport, 'len': length - 8, 'type': int.from_bytes(payload[:4], 'little')}), flush=True)
