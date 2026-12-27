import hashlib
import ipaddress
import json
import socket
import sys
import urllib.request

size = 16 * 1024 * 1024
payload = bytes(size)
checksum = hashlib.sha256(payload).hexdigest()
peer = ipaddress.ip_address(sys.argv[1])
base = f'http://[{peer}]:8080' if peer.version == 6 else f'http://{peer}:8080'
with urllib.request.urlopen(f'{base}/blob', timeout=40) as response:
    data = response.read(size + 1)
    assert len(data) == size and hashlib.sha256(data).hexdigest() == checksum
with urllib.request.urlopen(f'{base}/upload', data=payload, timeout=40) as response:
    assert response.read(100).decode().strip() == checksum
sizes = [64, 512, 1200]
with socket.socket(socket.AF_INET6 if peer.version == 6 else socket.AF_INET, socket.SOCK_DGRAM) as sock:
    sock.settimeout(8)
    sock.connect((str(peer), 8081))
    for count in sizes:
        data = bytes([count % 251]) * count
        sock.send(data)
        assert sock.recv(65535) == data
print(json.dumps({'peer': str(peer), 'bytes_each_direction': size, 'sha256': checksum, 'udp_payloads': sizes}))
