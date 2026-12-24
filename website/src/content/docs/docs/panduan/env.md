---
title: Mengisi env
description: Menyimpan env aplikasi, untuk semua server atau per server.
sidebar:
  order: 5
---

1. Buka project, lalu **Env vault**.
2. Isi satu per satu, atau pilih **Bulk .env** untuk menempel isi file `.env` sekaligus.
3. Klik **Save variables**, lalu **Deploy now**.

* Perubahan **baru berlaku setelah deploy berikutnya**. Tombol restart tidak memakai nilai baru.
* `.env` di folder aplikasi ditimpa setiap deploy, jadi jangan mengeditnya langsung di server.
* Untuk nilai yang berbeda per server, buka **Targets**, lalu **Own env values**. Nilai di sana menggantikan nilai bersama.
