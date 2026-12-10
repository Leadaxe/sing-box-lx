# 012 — RUN-PLAN: running the `LX_CONN_TRACE` probe on a device

> 🌐 Русская версия: **[RUN-PLAN.ru.md](RUN-PLAN.ru.md)**.

A plan for **our** side (LxBox/diagnostics) after the core team hands over an
lx core built with the probe from [PROBE.md](PROBE.md). The goal of the run is to resolve the fork:
`read=0` (a defect above copy, in the proxy decryption) vs `read>0, write=0` (the write
into gVisor tun is stuck) vs `read>0, write>0` (it moved, look at err/lag).

## Preconditions

- ✅ **The test build is ready (22.06.2026):** the APK with the probe is built —
  `app/build/app/outputs/flutter-apk/app-arm64-v8a-release.apk` (29.3 MB).
  The probe is confirmed in `lib/arm64-v8a/libbox.so` (strings `LX_CONN_TRACE`,
  `conn_trace_lx.go`). The AAR probe is swapped into `app/android/app/libs/libbox.aar`
  (sha `221c0e35…`), the version label is reset to `lx-conn-trace-probe`, built bypassing
  `fetch-libbox.sh` (otherwise it would re-download the release). **Release backup:**
  `/tmp/libbox-release-backup.aar` (sha `c50786a6…`, =`v1.13.13-lx.14`) +
  `/tmp/.libbox.version.backup` — for rolling back after the run.
- ⚠️ **Delivering env `LX_CONN_TRACE=1` into the core process is NOT solved in code.** The `Libbox` API
  has no `Setenv`; `os.Getenv` in Go reads the process env. A candidate for a rooted device:
  the Android wrap property — `adb shell su -c 'setprop wrap.com.leadaxe.lxbox "LX_CONN_TRACE=1 "'`
  then restart the application (Zygote starts the process with this env). **Check on
  hardware that the probe activated** (in the core log, with a hanging zombie, lines
  `lx-trace download tick#k` must appear). If the wrap property does not work — ask the core team
  for a Kotlin change (`os.Setenv`/JNI before `Libbox.setup`) or reading the flag from the config.
- CPH2411: USB is unstable at 100% charge; the wifi-adb IP floats (.181/.219) — check,
  `ensure-wifi-adb.sh`. At the moment the APK was ready the device was disconnected — replug the cable.
- The Debug API is alive: `adb forward tcp:9269 tcp:9269`, the token from the memory `project_dev_endpoints`.

## Installing the build

```
adb install -r app/build/app/outputs/flutter-apk/app-arm64-v8a-release.apk
adb shell am start -n com.leadaxe.lxbox/.MainActivity   # start it so that the Debug API listens
```
versionCode is auto-aligned (§125, vc=2xxx) → it installs over the release without a downgrade.

## Steps

1. **Bring up the core log stream INTO A FILE beforehand** (not through `timeout` — it does not exist on macOS,
   this broke the previous run, see SPEC clarification no. 2):
   ```
   curl -s -N -H "Authorization: Bearer $TOKEN" "http://localhost:9269/logs?source=core" \
     | tee /tmp/lx_trace_run.log
   ```
   (in the background; redirect to a file, without a `timeout` wrapper.)

2. **In parallel — a synchronized double pcap** (as in the successful run): tun0 (WhatsApp edge
   :443) + wlan0 (the exit server port), with ONE adb command (a single clock), from the moment of the SYN.

3. **Provoke a zombie** (the user — live WhatsApp/Telegram; or a quick
   trigger `PUT /proxies/<selector>` by switching the node, remembering that in production the bug is "not on switching").

4. **Catch the zombie** with 1-Hz polling of `/connections` — record `destinationIP` + `sourcePort`.

5. **Take the probe log.** The probe logs TWO forms (PROBE no. 3 + the section "Gate and overhead"):
   - `lx-trace download tick#k: read=… write=…` — periodically (default 5s), **while the zombie
     hangs**. For a hanging zombie this is the direct snapshot: a series `tick#1 write=0`,
     `tick#2 write=0`… shows the stuck in real time, there is NO need to break it.
   - `lx-trace download final: read=… write=… err=…` — once, on unsticking
     (↓0→↓2820) or on a break (`DELETE /connections/<id>`).
   Look in `/tmp/lx_trace_run.log` for the lines `lx-trace download` for the needed conn (match
   with `destinationIP`/`sourcePort` from step 4).

6. **Match** the found line with the pcap flow by time/volume (the same conn).

## Reading the result (the fork)

| Snapshot | Conclusion | Next investigation step |
|---|---|---|
| `read=0 write=0` | the proxy (reality/vless) did not hand out plaintext, although the pcap saw the encrypted 777B | dig **above** `connectionCopy`: vless/reality decryption/framing on download |
| `read>0 write=0` | bytes were read from upstream, not written into tun | confirmation of the SPEC hypothesis; dig the write into the gVisor tun socket (flush/blocking) |
| `read>0 write>0` | copy was moving | look at `err`/`timeout`; the cause is in the completion/lag, not a pure stuck |

## Tick period

The tick is already built in. The period is set by the value of `LX_CONN_TRACE`: `1`/`true` → 5s (default);
`3s`/`1s`/`500ms` → that period. For a hanging zombie 5s is enough; if a denser
snapshot of progress is needed — set `LX_CONN_TRACE=1s`. Remember: the more frequent the tick, the
more lines in the core log.

## Do not forget

- `LX_CONN_TRACE` — only for the duration of diagnostics (zero-copy splice is lost, half-close
  degrades into Close). After the run — turn it off / put the release core back.
- The method that worked and that must NOT be changed: synchronized tun0+wlan0 with ONE command
  (a single clock) + 1-Hz polling. Spot unsynchronized slices lie (a time skew).
