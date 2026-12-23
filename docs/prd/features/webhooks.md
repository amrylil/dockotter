# Webhook GitHub & GitLab

**Tujuan:** deploy otomatis saat ada push ke branch yang diikuti target.
**Kode:** `internal/webhook/`, `internal/api/webhooks.go`

## Endpoint

| Method | Path | Verifikasi |
| --- | --- | --- |
| POST | `/api/webhooks/github/{slug}` | `X-Hub-Signature-256`, HMAC-SHA256 dari raw body |
| POST | `/api/webhooks/gitlab/{slug}` | `X-Gitlab-Token` sama dengan `webhook_secret` |

Keduanya publik tanpa session. Perbandingan secret memakai waktu konstan. Batas body 5 MiB.

## Perilaku

| Kondisi | Response |
| --- | --- |
| Slug tidak ada | 404 |
| Signature atau token salah | 401 |
| GitHub event `ping` | 200 `{"status":"pong"}` |
| GitHub event selain `push` | 200 `{"status":"ignored"}` |
| Branch tidak diikuti target mana pun | 200 `{"status":"ignored","reason":"branch mismatch"}` |
| Branch dihapus | 200 `{"status":"ignored","reason":"branch deleted"}` |
| Project bermode `upload` | 400 |
| Push valid | 202 beserta record deployment |

- Branch dibandingkan dengan branch setiap target. Semua target yang cocok di-deploy dalam satu [rilis](releases.md).
- Pada mode `build` dengan registry, yang di-build adalah commit dari payload. Selain itu, runner men-deploy **ujung branch saat job berjalan**, bukan commit dari payload. Pada mode `build`, metadata commit diperbarui dari hasil checkout.
- Mode `pull` juga dipicu oleh push. Jika image dibangun CI dari push yang sama, webhook bisa berjalan sebelum image baru tersedia.
- URL dan secret ditampilkan di halaman Settings project.

## Batasan

- Tidak ada pengecekan pengiriman ganda. Payload yang dikirim ulang memicu deploy lagi.
- Handler GitLab tidak memeriksa jenis event; ia hanya mencocokkan `ref`.

## Kriteria penerimaan

- Tidak ada deployment yang dibuat sebelum verifikasi berhasil.
- Setelah `webhook_secret` diputar, secret lama langsung ditolak.

**Test:** `TestVerifyGitHubSignature`, `TestVerifyGitLabToken`, `TestParsePushPayloadsAndBranchMatching`, `TestWebhooksDeployHistoryAndRollbackAPI`
