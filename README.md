# GoLink — Go URL Shortener

Proyek backend REST API + Web UI untuk belajar **Go (Golang)** menggunakan standard library (`net/http`, `database/sql`, `log/slog`), mendukung mode **hybrid**: SQLite lokal (`modernc.org/sqlite`) untuk development dan **Supabase PostgreSQL** (`pgx/v5`) + **Vercel Serverless** untuk production.

## Struktur Proyek

```text
.
├── api/
│   ├── index.go                   # Entry point Vercel Serverless Function (memakai PostgreSQL)
│   └── index_test.go              # Unit test entrypoint Vercel
├── cmd/server/main.go             # Entry point server lokal (SQLite default, atau Postgres jika DATABASE_URL diisi)
├── internal/
│   ├── shortener/
│   │   ├── code.go                # Generator kode random base62 & validasi URL / custom code
│   │   └── code_test.go           # Unit test package shortener
│   ├── store/
│   │   ├── store.go               # Interface Store, URLRecord, dan sentinel errors
│   │   ├── sqlite.go              # Implementasi SQLite untuk lokal & unit test
│   │   ├── sqlite_test.go         # Unit test CRUD & click counter dengan :memory:
│   │   ├── postgres.go            # Implementasi PostgreSQL (Supabase) via pgxpool
│   │   └── postgres_test.go       # Unit test error mapping & optional integration test Postgres
│   └── handler/
│       ├── handler.go             # HTTP router (Go 1.22+ ServeMux), handlers, dynamic BASE_URL, //go:embed Web UI
│       ├── handler_test.go        # Integration test endpoint HTTP, Web UI, dan dynamic BASE_URL
│       └── web/
│           ├── index.html         # Halaman dashboard Web UI
│           ├── styles.css         # Styling responsif tanpa dependency eksternal
│           └── app.js             # Logika Vanilla JS terhubung ke REST API
├── supabase/
│   └── schema.sql                 # SQL schema tabel urls (opsional jika ingin buat manual di SQL Editor)
├── .env.example                   # Contoh konfigurasi environment variables
├── .gitignore
├── go.mod
├── vercel.json                    # Konfigurasi rewrite semua route ke /api/index
└── README.md
```

## Menjalankan Server

Pastikan terminal baru dibuka setelah instalasi Go agar perintah `go` terbaca di `PATH`.

```powershell
go run ./cmd/server
```

Server berjalan default di `http://localhost:8080`. Buka alamat tersebut di browser untuk langsung mencoba tampilan web (**GoLink**), membuat short URL, melihat hitungan klik, menyalin link, atau menghapus link.

### Konfigurasi Environment Variables

| Variabel       | Default                 | Keterangan                                                                 |
| -------------- | ----------------------- | -------------------------------------------------------------------------- |
| `DATABASE_URL` | *(kosong)*              | Connection string PostgreSQL/Supabase. Jika kosong, server lokal pakai SQLite |
| `PORT`         | `8080`                  | Port HTTP server lokal                                                     |
| `DB_PATH`      | `shortener.db`          | Lokasi file database SQLite (jika `DATABASE_URL` kosong)                   |
| `BASE_URL`     | `http://localhost:8080` | Base URL untuk `short_url` (di Vercel kosongkan agar otomatis deteksi domain) |

Contoh menjalankan lokal langsung terhubung ke Supabase:

```powershell
$env:DATABASE_URL = "postgresql://postgres.<PROJECT_REF>:<DB_PASSWORD>@aws-0-<REGION>.pooler.supabase.com:6543/postgres?sslmode=require"
go run ./cmd/server
```

Contoh menjalankan lokal dengan SQLite di port lain:

```powershell
$env:PORT = "9090"
$env:BASE_URL = "http://localhost:9090"
go run ./cmd/server
```

## Deploy ke Vercel + Supabase

1. **Buat database di Supabase:**
   - Buat project baru di [supabase.com](https://supabase.com).
   - Buka **Connect** (atau **Project Settings -> Database -> Connection string**) → pilih **Transaction pooler** (port **6543**), lalu salin URL PostgreSQL-nya dan isi password database kamu.
   - *(Opsional)* Kamu bisa menjalankan [supabase/schema.sql](supabase/schema.sql) di **SQL Editor** Supabase, atau biarkan backend membuat tabel `urls` otomatis saat request pertama masuk.
2. **Push ke GitHub (`golink`):**
   - Buat repository kosong bernama `golink` di GitHub (tanpa centang *Add a README* atau `.gitignore`), lalu jalankan:
     ```powershell
     git remote add origin https://github.com/<USERNAME>/golink.git
     git push -u origin main
     ```
   - File `.env` dan `*.db` otomatis diabaikan oleh `.gitignore`.
3. **Import ke Vercel:**
   - Buka [vercel.com](https://vercel.com) → **Add New Project** → pilih repository GitHub kamu.
   - Masuk ke **Settings -> Environment Variables**, tambahkan:
     - Name: `DATABASE_URL`
     - Value: connection string Supabase Transaction Pooler (port `6543`) tadi.
   - `BASE_URL` tidak perlu diisi—backend otomatis mendeteksi domain `https://<project>.vercel.app` dari header request Vercel (`X-Forwarded-Proto` dan `X-Forwarded-Host`).
   - Klik **Deploy**. Setelah selesai, buka URL `.vercel.app` kamu di browser.

## Menjalankan Unit & Integration Tests

```powershell
go test -v ./...
```

## Daftar Endpoint & Contoh Request

- `GET /` — Halaman dashboard Web UI (`//go:embed`)
- `GET /static/*` — Asset statis Web UI (`styles.css`, `app.js`)
- `GET /api` — Info layanan & daftar endpoint (JSON)
- `GET /health` — Health check (`{"status":"ok"}`)
- `POST /api/shorten` — Buat short URL baru (kode otomatis atau `custom_code` opsional)
- `GET /api/urls` — Lihat maksimal 50 short URL terbaru
- `GET /api/stats/{code}` — Lihat detail dan jumlah klik (`clicks`)
- `DELETE /api/urls/{code}` — Hapus short URL
- `GET /{code}` — Redirect `302` ke URL asli dan menambah hitungan klik

### Contoh di PowerShell (`Invoke-RestMethod`)

```powershell
# 1. Buat short URL dengan custom code
Invoke-RestMethod -Method Post -Uri "http://localhost:8080/api/shorten" `
  -ContentType "application/json" `
  -Body '{"url":"https://go.dev","custom_code":"golang"}'

# 2. Lihat daftar short URL
Invoke-RestMethod -Method Get -Uri "http://localhost:8080/api/urls"

# 3. Cek statistik klik
Invoke-RestMethod -Method Get -Uri "http://localhost:8080/api/stats/golang"

# 4. Hapus short URL
Invoke-RestMethod -Method Delete -Uri "http://localhost:8080/api/urls/golang"
```

### Contoh dengan `curl.exe`

```powershell
curl.exe -X POST http://localhost:8080/api/shorten -H "Content-Type: application/json" -d "{\"url\":\"https://go.dev\",\"custom_code\":\"golang\"}"
curl.exe -i http://localhost:8080/golang
curl.exe http://localhost:8080/api/stats/golang
curl.exe -X DELETE http://localhost:8080/api/urls/golang
```

## Ide Latihan Lanjutan

Setelah paham alur kode di atas, kamu bisa kembangkan sendiri:
1. **URL Expiration (`expires_at`)** — tambahkan kolom kedaluwarsa opsional dan kembalikan `410 Gone` jika sudah lewat waktu.
2. **Rate Limiting Middleware** — batasi request per IP menggunakan `sync.Mutex` + token bucket atau `golang.org/x/time/rate`.
3. **Auth / API Key** — lindungi endpoint `POST /api/shorten` dan `DELETE /api/urls/{code}` dengan Bearer token atau Supabase Auth.
4. **Dockerize** — buat multi-stage `Dockerfile` untuk menghasilkan binary kecil dan ringan.
