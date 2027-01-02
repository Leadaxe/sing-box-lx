# SPEC: 216 — XHTTP_UPLOAD_409

> 🌐 Русская версия: **[SPEC.ru.md](SPEC.ru.md)**.

**Feature:** [XHTTP](../../FEATURES/002-XHTTP/FEATURE.md) · register [HOTFIXES](../../FEATURES/004-HOTFIXES/FEATURE.md)

| Field | Value |
|-------|-------|
| Type | B (bug) — our own: a site that answers in the middle of an upload and closes loses its answer over XHTTP |
| Status | I (implemented) — in releases since `v1.14.12-lx.64` and `v1.15.0-lx.1-rc.17`; checked against a live Xray and a server that answers `409` ([HISTORY.md](HISTORY.md)) |
| Build tag | `with_xhttp` |
| Related | [141](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.md) (the packet-up uplink), [142](../142-XHTTP_CLIENT_AUDIT/SPEC.md) (the end of the stream-up uplink), [076](../076-XHTTP_XMUX_BREAKER/SPEC.md) (the breaker of the pool) |

## Problem

A site may refuse a large upload before it has read it: it answers `403` or `413` and closes the connection. The server then ends the uplink of the session, while the answer is still on its way to the client:

| Mode | How the server ends the uplink |
|---|---|
| `packet-up` | refuses the POSTs of the session: Xray with `500`, other servers with `409` |
| `stream-up` | ends the response to the upload request |
| `stream-one` | ends the only response; the HTTP layer stops reading the body of the request |

The client lost the answer in two ways. In `packet-up` any refused POST closed the download at once. And in every mode `Write` returned the error at once, on which the router closes both directions, with the answer read in part. The user saw a broken connection instead of the refusal of the site.

## Rule

1. When the server has ended the uplink, the download is read to its end. `Write` waits for that end and returns the error of the uplink after it.
2. The wait is limited: 15 s without a new byte of the answer and 30 s in all. Then `Write` returns the error, and in `packet-up` the download is closed too, as before. The limits are counted from the end of the uplink, or from the first `Write` after it in the streamed modes, not from every `Write`. There is no option for them.
3. In `packet-up` the uplink is ended by `409` and `500`. Any other failure, that is another status, a network error or a timeout, is a lost packet: the server will not deliver what comes after it, so the stream dies at once ([141](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.md)).
4. In `stream-up` it is ended by the end of the response and by `409`. Another status and a network error are reported at once, a response torn off after its `200` included.
5. Closing the connection, an expired deadline and a failed download end the wait at once.
6. For the breaker of the pool `409` is no failure: it is about the session, not about the connection. A burst of `500` from one stream counts as one failure.

## Difference from Xray

Xray keeps the download as well, but its `Write` returns the error at once, and its proxy then closes both directions. So the Xray client loses the answer in the same cases as our client did: see the table below.

## Price

- After a refusal with `500` that did not mean the end of the session, the stream lives on until the download ends, 30 s at most and 15 s if it is silent. Before, it died at once.
- `Write` is parked for that time. For a multiplexed connection over XHTTP this holds the writes of all its streams, and a new session is opened only after it.
- An answer that takes longer than 30 s after the refusal is cut, as before.
- If the client reads nothing for 15 s after the refusal, the rest of the answer is lost, as before.
- A site that closes without reading the rest of the request may lose its answer before the server has read it. That happens between the site and the server, the client cannot help there.

## Checked

GitHub Actions, 2026-12-29: a link of 10 Mbit/s with 20 ms each way, `curl` sends 16 MB, the site answers `403` with 128 KB after the first 100 KB. The number of whole answers of 30; both lines gave the same picture, the figures are `lx` / `lx-1.15`.

A server that answers `409` while the answer is on its way:

| HTTP, mode | `lx.63` / `rc.16` | The fix | Xray v26.12.22 client |
|---|---|---|---|
| HTTP/1.1, `packet-up` | 24 / 23 | 30 / 30 | 30 / 30 |
| HTTP/1.1, `stream-up` | 0 / 0 | 30 / 30 | 0 / 0 |
| HTTP/2, `packet-up` | 1 / 1 | 30 / 30 | 0 / 2 |
| HTTP/2, `stream-up` | 0 / 0 | 30 / 30 | 0 / 0 |
| `stream-one`, both versions | 30 / 30 | 30 / 30 | 30 / 30 |

A stock Xray v26.12.22 server:

- A site that closes 0.1 s after the answer, HTTP/1.1, `stream-up`: 0 of 30 on `lx.63`, on `rc.16` and with the Xray client, 30 of 30 with the fix.
- With 0.4 s, or a site that reads on before it closes, nearly every answer comes whole with every client. One request of 30 broke with the fix on `lx-1.15` (HTTP/1.1, `packet-up`); on 300 more requests per line it did not happen again, see [HISTORY.md](HISTORY.md).
- The refusals in `packet-up` were all `500`, never `409`.

## Code

`awaitEnd` in `transport/v2rayxhttp/late_reader.go` waits for the end of the download. `packetup.go`: `sessionOverStatus`, `abort`, `Write`. `conn.go`: `streamConn.Write`, `uploadFailed` (the end of the uplink) and `uploadBroken` (a failure). `xmux.go`: `exchange` and the neutral `409`.

## Acceptance

1. The answer of a site comes whole in the middle of an upload: `auto`, `packet-up`, `stream-up` and `stream-one` over HTTP/1.1, HTTP/2 and HTTP/3, with `409` and `500` (`TestEarlyAnswer*`).
2. Several POSTs refused at once, before the headers of the download and after them: the answer is read to the end, `Write` returns the refusal after it, the breaker counts 0 for `409` and 1 for `500` (`TestPacketUpSessionOver`).
3. A server that never ends the download holds neither `Read` nor `Write` longer than the limit of silence, and one that keeps sending no longer than the limit in all; the later `Write`s do not wait again; pauses shorter than the limit do not cut the answer (`TestPacketUpSessionOverSilent`, `TestPacketUpSessionOverTotal`, `TestAwaitEndLimits`, `TestPacketUpSessionOverProgress`). A torn response of `stream-up` is reported at once (`TestStreamUpTornUploadResponse`).
4. Closing in the middle of the answer releases both at once and leaves no goroutines (`TestPacketUpSessionOverClose`).
5. The tests of [141](../141-XHTTP_PACKET_UP_PIPELINE/SPEC.md) are unchanged: a `502` kills the stream at once.
6. By hand, not done: the live server where the defect was found.
