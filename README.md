# OC-Lite

**OC-Lite** adalah web app lokal ringan (*Aptakube Lite* untuk **OpenShift** dan **Kubernetes**) yang ditulis menggunakan Go (`net/http` + `k8s.io/client-go`) dengan antarmuka web tertanam (*single binary*).

Dirancang khusus untuk kebutuhan operasional harian tanpa harus menginstal agen atau CRD apa pun di cluster:
- **Rollout Restart & Scale** (`Deployment`, `DeploymentConfig` via `/instantiate`, `StatefulSet`, `DaemonSet`)
- **Deployment / Workload Aggregated Logs** — streaming log dari semua replica Pod milik suatu workload secara bersamaan dengan label warna per Pod dan filter per Pod
- **Pod Overview / Describe** — ringkasan status, Node/IP, QoS, kondisi Pod, alasan crash terakhir (`OOMKilled` / exit code), CPU/Memory requests & limits, probes, referensi Secret/ConfigMap yang bisa diklik, dan Events khusus Pod
- **Live Pod Logs Streaming** via SSE (pilih container/initContainer, tail lines, follow, previous crash log, filter teks, pause/resume, download `.log`)
- **View & Edit YAML + Diff Preview** — *syntax highlighting*, pencarian baris, toggle sembunyikan `managedFields`, edit YAML langsung dengan pratinjau diff (Before vs After) sebelum apply
- **View & Edit Secret + Diff Preview** — otomatis decode Base64 di memori, **tersamarkan / masked secara default**, pencarian key, tambah/ubah/hapus key dengan pratinjau diff (tersamarkan secara default) dan auto-encode Base64 saat simpan
- **View & Edit ConfigMap + Diff Preview**, **Routes (OpenShift)**, **Services**, **Events**, & **Delete Pod**

---

## 1. Cara Menjalankan

### A. Menjalankan Langsung (Cluster Asli via Kubeconfig / Token `oc` Lokal)

Pastikan Go sudah terpasang (Go 1.24+ / `GOTOOLCHAIN=auto` bawaan Go modern):

```bash
cd oc-lite
go run .
```

Atau build menjadi 1 file executable terlebih dahulu:

```bash
go build -o oc-lite .
./oc-lite
```

Lalu buka browser Anda ke:
`http://127.0.0.1:8088`

### B. Menjalankan Mode Demo (Tanpa Cluster OpenShift)

Untuk mencoba seluruh fitur secara lokal dengan simulasi cluster OpenShift 4.16 (`ocp-prod-jakarta` dan `ocp-staging-dev`):

```bash
go run . --demo
```

### Opsi Flag CLI

| Flag | Default | Keterangan |
| :--- | :--- | :--- |
| `--addr` | `127.0.0.1:8088` | Alamat host & port HTTP server lokal |
| `--kubeconfig` | *(auto)* | Path custom file kubeconfig (jika tidak diisi, membaca `$KUBECONFIG` atau `~/.kube/config`) |
| `--demo` | `false` | Mengaktifkan cluster simulasi OpenShift bawaan (bisa juga via `OC_LITE_DEMO=1`) |
| `--dev` | `false` | Melayani file frontend dari `./web` secara langsung (tanpa rebuild) |

---

## 2. Cara Koneksi dengan Token `oc` Lokal

Ada **3 cara** menghubungkan OC-Lite ke cluster OpenShift Anda:

1. **Otomatis dari `~/.kube/config` / `$KUBECONFIG` (Direkomendasikan)**
   Jalankan login di terminal seperti biasa:
   ```bash
   oc login --token=<TOKEN_ANDA> --server=https://api.<cluster-domain>:6443
   ```
   OC-Lite membaca file kubeconfig lokal secara **read-only** dan otomatis menampilkan context OpenShift Anda. Jika token kedaluwarsa (`401 Unauthorized`), jalankan ulang `oc login` di terminal lalu klik **Reload Config** di UI.

2. **Paste Perintah `oc login` di Menu `+ OC Token`**
   Buka **OpenShift Web Console → klik username di pojok kanan atas → Copy login command → Display Token**, salin baris `oc login --token=... --server=...`, lalu klik tombol **`+ OC Token`** di kanan atas UI OC-Lite dan tempel perintahnya.

3. **Import Sesi `oc` CLI Aktif**
   Jika CLI `oc` terdeteksi sudah login di mesin Anda, modal **`+ OC Token`** akan menampilkan tombol **Import Active Session** untuk menarik server & token langsung di memori backend.

---

## 3. Build Binary Lintas Platform

Karena seluruh aset HTML/CSS/JS tertanam (`//go:embed web/*`), hasil build berupa 1 file executable mandiri:

```bash
# Linux (amd64)
GOOS=linux GOARCH=amd64 go build -o oc-lite-linux-amd64 .

# macOS Apple Silicon (arm64)
GOOS=darwin GOARCH=arm64 go build -o oc-lite-darwin-arm64 .

# Windows (x64)
GOOS=windows GOARCH=amd64 go build -o oc-lite-windows-amd64.exe .
```

---

## 4. Catatan Keamanan

- **Loopback Only:** Secara default server hanya listen di `127.0.0.1:8088` agar tidak terekspos ke jaringan luar.
- **Read-Only Kubeconfig:** OC-Lite **tidak pernah menulis atau mengubah** file `~/.kube/config` Anda.
- **Token di Memori Saja:** Token yang dimasukkan lewat `+ OC Token` hanya disimpan di RAM proses lokal dan tidak pernah dikirim balik ke browser atau disimpan ke disk.
- **Secret Masking:** Nilai Secret yang di-decode dari Base64 selalu disamarkan (`••••`) secara default dan tidak pernah dikirim pada endpoint daftar Secret.
- **Proteksi CSRF:** Request mutasi (`POST`, `DELETE`) menolak header `Origin` lintas domain dan `Sec-Fetch-Site: cross-site`.
