-- Enable Trigram extension for fuzzy search (name matching)
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE IF NOT EXISTS users (
    user_id BIGINT PRIMARY KEY, -- Telegram User ID
    username TEXT,
    first_name TEXT,
    last_seen_at TIMESTAMP WITH TIME ZONE DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS files (
    id SERIAL PRIMARY KEY,
    telegram_file_id TEXT NOT NULL,         -- Dynamic ID for downloading/sending
    telegram_unique_id TEXT NOT NULL UNIQUE, -- Static ID for deduplication
    file_hash CHAR(64) NOT NULL,            -- SHA-256
    file_name TEXT NOT NULL,
    file_size BIGINT NOT NULL,
    mime_type TEXT,
    category TEXT NOT NULL,                 -- image, video, audio, archive, document, other
    extension TEXT NOT NULL,
    sender_id BIGINT REFERENCES users(user_id),
    created_at TIMESTAMP WITH TIME ZONE DEFAULT NOW(),
    
    -- Constraint: Ensure unique ID integrity
    CONSTRAINT uq_telegram_unique_id UNIQUE (telegram_unique_id)
);

-- Indices for browsing performance
CREATE INDEX idx_files_category ON files(category);
CREATE INDEX idx_files_extension ON files(extension);
CREATE INDEX idx_files_created_at ON files(created_at);

-- Trigram index for fuzzy search on filenames
CREATE INDEX idx_files_name_trgm ON files USING gin (file_name gin_trgm_ops);

-- B-Tree index for size range queries
CREATE INDEX idx_files_size ON files(file_size);
