-- Jalankan script ini di Supabase SQL Editor (opsional, karena backend juga auto-create saat startup).
CREATE TABLE IF NOT EXISTS public.urls (
    id BIGSERIAL PRIMARY KEY,
    code TEXT NOT NULL UNIQUE,
    original_url TEXT NOT NULL,
    clicks BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
