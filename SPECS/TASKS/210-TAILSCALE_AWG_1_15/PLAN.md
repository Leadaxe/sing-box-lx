# Implementation plan

> 🌐 Русская версия: **[PLAN.ru.md](PLAN.ru.md)**.

1. Start from LX `34f18cfdc`. Build the unmodified Linux core and inspect the new control, data transport, and security boundaries.
2. Reuse the standalone AWG layer through a small per-client interface in `sing-tailscale`. Use native control, UDP, and DERP dialers and preserve the relay-only setting.
3. Verify with a pinned independent peer over direct UDP and DERP, then validate VLESS as a peer-data carrier and failures.
4. Bridge the transport status and ship Linux launcher and Android builds after the Linux core gate passes. Verify the remaining clients afterward.

5. Merge LX `1970250ad` and retain the AWG Tailscale fork pin, whose parent matches the updated upstream Tailscale pin. Regenerate the command protocol from the merged schema and verify the rc.13 API.
