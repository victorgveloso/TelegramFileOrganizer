Telegram File Organizer Bot

A production-ready Telegram bot written in Go that organizes files shared in a chat. It supports browsing by file type and extension, and offers an advanced search engine.

Features

Automatic File Tracking: Hashes and stores metadata for every file sent.

Deduplication: Identifies duplicate files using SHA-256 hashes.

Two Interaction Modes:

Browse: Navigate by Type -> Extension -> Alphabetical Buckets.

Search: Advanced filtering (e.g., size:>10mb name:report).

Database Agnostic: Supports PostgreSQL (Production) and SQLite (Development/Low-Resource).

Safe & Secure: Rate limiting, bounded downloads, and session cleanup.

Configuration

Create a .env file:

TELEGRAM_TOKEN=your_bot_token
# Choose 'sqlite' or 'postgres'
DB_TYPE=sqlite
# For SQLite: path to file. For Postgres: connection string
DATABASE_URL=bot.db 


Running

With SQLite (Simplest)

export DB_TYPE=sqlite
export DATABASE_URL=bot.db
go run main.go


With PostgreSQL

export DB_TYPE=postgres
export DATABASE_URL=postgres://user:pass@localhost:5432/bot?sslmode=disable
go run main.go


Search Syntax

Users can send text messages to search:

name:invoice - Search by filename.

size:>100mb - Files larger than 100MB.

date:2023-01-01 - Files uploaded after this date.

size:<5mb name:jpg - Combined queries.

Architecture

Handlers: Manage Telegram updates.

Store Interface: Abstract DB layer (Postgres/SQLite).

SessionStore: In-memory TTL cache for search pagination.

MenuBuilder: Generates paginated inline keyboards.

CI/CD

Includes GitHub Actions for:

Build verification

Unit testing
