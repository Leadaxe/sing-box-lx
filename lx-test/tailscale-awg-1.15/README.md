# Isolated Linux Tailscale AWG matrix

The harness runs entirely in Linux user and network namespaces and uses disposable node state, TLS certificates and auth keys. It requires `ip`, `unshare`, `nsenter`, `curl`, `openssl`, Python 3 and user namespaces with access to `/dev/net/tun`.

Set `lab` to an absolute, private temporary directory. Put the Headscale server binary at `$lab/headscale` and the independent tsnet probe at `$lab/reference`. The pinned Headscale v0.29.9 image digest is `sha256:283bc78297214ae91da36c90ac0ee71c81a98afc2d47e0f4bd1eecde049ae1c8`. The reference used for this matrix is the AWG 3.1 probe from the earlier fixture, built against `github.com/LiuTangLei/wireguard-go v0.0.34`, with binary SHA-256 `60f822678c4fe250d7b3864fda1f036fc1af313433c7540c4ae9a677e258c816`. It accepts a typed JSON profile and serves `/status` and `/probe` on port 9080. The independent wire implementation is separate from the LX checkout.

Build the core with `make -f Makefile.lx lx-build`, then from the repository root run each case with its fresh namespace.

```sh
for scenario in 'plain direct' 'awg2 direct' 'awg2 derp' 'awg3 direct' 'awg3 derp' 'awg2 vless-udp' 'awg3 vless-derp'; do
    set -- $scenario
    unshare -Urn lx-test/tailscale-awg-1.15/case.sh "$lab" "$PWD/sing-box" "$1" "$2"
done
```

The VLESS cases leave the control connection native. The UDP case verifies the independent peer's observed egress address and the DERP case checks the VLESS origin's relay connection. Both capture the native peer UDP path and stop their own proxy to check for bypass. The forced-DERP AWG 3.1 case also restarts the core against the same state and verifies node identity. All case directories contain private test credentials and should stay out of version control.

For mixed clients, use a Headscale release with the peer capability-version fix from v0.29.8. Headscale v0.29.7 can cause 1.15 to expect a hybrid handshake from an older peer. This matrix covers the independent AWG peer's classical WireGuard handshake and does not change hybrid negotiation.
