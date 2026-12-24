---
title: Menambahkan registry
description: Memakai GHCR, Docker Hub, atau registry sendiri untuk menyimpan image.
sidebar:
  order: 2
---

Registry menyimpan image, dan wajib jika satu project di-deploy ke lebih dari satu server. Pilihannya GHCR, Docker Hub, atau registry HTTPS lain.

Di **Registries**, klik **Add registry**, lalu isi dua login:

| Login | Dipakai di | Izin token | GHCR (classic token) | Docker Hub (access token) |
| --- | --- | --- | --- | --- |
| Push login | Panel saja | Tulis | `write:packages` | Read & Write |
| Pull login | Semua server | Baca saja | `read:packages` | Read-only |

Klik **Test login** dari setiap node. Tes ini memastikan server bisa menjangkau registry.
