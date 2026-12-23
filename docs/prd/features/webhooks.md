# Webhook GitHub & GitLab

**Tujuan:** deploy otomatis saat ada push ke branch yang diikuti target.
**Kode:** `internal/webhook/`, `internal/modules/webhooks/`

## Endpoint

| Method | Path | Verifikasi |
| --- | --- | --- |
| POST | `/api/webhooks/github/{slug}` | `X-Hub-Signature-256`, HMAC-SHA256 dari raw body |
| POST | `/api/webhooks/gitlab/{slug}` | `X-Gitlab-Token` sama dengan `webhook_secret` |
| POST | `/api/webhooks/github/{slug}/status` | Sama dengan webhook GitHub |
| POST | `/api/webhooks/gitlab/{slug}/status` | Sama dengan webhook GitLab |

Semuanya publik tanpa session. Perbandingan secret memakai waktu konstan. Batas body 5 MiB.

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
| `image_tag` tidak valid, atau project bukan mode `pull` | 400 |
| Push valid | 202 beserta record deployment |

- Branch dibandingkan dengan branch setiap target. Semua target yang cocok di-deploy dalam satu [rilis](releases.md).
- Pada mode `build` dengan registry, yang di-build adalah commit dari payload. Selain itu, runner men-deploy **ujung branch saat job berjalan**, bukan commit dari payload. Pada mode `build`, metadata commit diperbarui dari hasil checkout.
- Mode `pull` juga dipicu oleh push. Jika image dibangun CI dari push yang sama, webhook dari repo bisa berjalan sebelum image baru tersedia. Panggil webhook dari workflow-nya, seperti di bawah.
- URL dan secret ditampilkan di halaman Settings project.

## Dipanggil dari workflow CI

Untuk image yang di-build GitHub Actions atau GitLab CI. Workflow memanggil webhook yang sama setelah image di-push, lalu menunggu hasilnya. Contoh lengkap: [github-actions-deploy.yml](../../examples/github-actions-deploy.yml).

- Payload boleh ditambah `image_tag` di tingkat teratas, misalnya hash commit. Nilainya menjadi `IMAGE_TAG` di setiap target dan dicatat, sehingga versi itu bisa di-[rollback](deployment.md#rollback).
- File Compose harus memakai tag itu: `image: ghcr.io/org/app:${IMAGE_TAG:-main}`. Jika tidak, deployment gagal di langkah `pull`.
- **Jangan pasang juga webhook di pengaturan repo.** Push yang sama akan men-deploy dua kali, dan yang pertama berjalan sebelum image siap.

Endpoint `status` menerima `{"release_id": 12}`; nilainya ada di `deployment.release_id` pada response webhook. Rilis milik project lain dibalas 404.

```json
{"status": "failed", "targets": [
  {"name": "Pemda A", "status": "success"},
  {"name": "Pemda B", "status": "failed", "failed_step": "pull"}
]}
```

- `status` adalah `running` sampai semua target selesai, lalu `success` atau `failed`. Yang dihitung adalah percobaan terakhir setiap target.
- Log CI bisa terbuka untuk umum, jadi pesan error dan path server tidak dikirim. Nama target tetap terlihat.
- Response webhook berisi path log di server. Jangan dicetak ke log CI.

## Batasan

- Tidak ada pengecekan pengiriman ganda. Payload yang dikirim ulang memicu deploy lagi.
- Handler GitLab tidak memeriksa jenis event; ia hanya mencocokkan `ref`.

## Kriteria penerimaan

- Tidak ada deployment yang dibuat sebelum verifikasi berhasil.
- Setelah `webhook_secret` diputar, secret lama langsung ditolak.

**Test:** `TestVerifyGitHubSignature`, `TestVerifyGitLabToken`, `TestParsePushPayloadsAndBranchMatching`, `TestParseImageTag`, `TestWebhooksDeployHistoryAndRollbackAPI`, `TestWebhookFromWorkflow`
