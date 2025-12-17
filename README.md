📁 Telegram File Organizer Bot
==============================

**A high-performance, scalable Telegram bot for managing, indexing, and searching files within your communities.**

![Go Version](https://www.google.com/search?q=https://img.shields.io/badge/Go-1.21%2B-00ADD8%3Fstyle%3Dflat%26logo%3Dgo)![DB Support](https://www.google.com/search?q=https://img.shields.io/badge/Database-PostgreSQL%2520%257C%2520SQLite-336791%3Fstyle%3Dflat%26logo%3Dpostgresql)![Cache Support](https://www.google.com/search?q=https://img.shields.io/badge/Cache-Redis%2520%257C%2520In--Memory-DC382D%3Fstyle%3Dflat%26logo%3Dredis)![License](https://www.google.com/search?q=https://img.shields.io/badge/License-MIT-green%3Fstyle%3Dflat)![Build Status](https://www.google.com/search?q=https://img.shields.io/badge/Build-Passing-brightgreen%3Fstyle%3Dflat)

* * *

📖 OverviewThis bot serves as a central repository for files shared in Telegram chats. It automatically ingests, hashes, and categorizes every file sent to it (or the groups it manages), allowing users to browse their file history via a structured interactive menu or find specific items using a powerful query engine.It is designed with modularity in mind, supporting both lightweight deployments (SQLite + In-Memory) and production-grade clusters (PostgreSQL + Redis).✨ Key Features

### 🔍 Advanced Search

Query files using natural language syntax. Filter by name, size ranges, dates, and types.

`size:>50mb name:report date:2023`

### 📂 Smart Browsing

Navigate files hierarchically without typing.

**Categories** → **Extensions** → **A-Z Buckets** → **Files**

### ⚡ Performance First

*   **Streaming Hash:** Calculates SHA-256 without loading large files into RAM.
*   **Deduplication:** Prevents duplicate storage of identical files.
*   **Pagination:** Handles lists of thousands of files gracefully.

### 🛠 Flexible Stack

*   **PostgreSQL:** For robust production data.
*   **SQLite:** For zero-config local development.
*   **Redis:** Optional session storage for search contexts.

🚀 Getting StartedPrerequisitesGo 1.21 or higherTelegram Bot Token (from @BotFather)(Optional) PostgreSQL or Redis instancesInstallationClone the repositorygit clone \[https://github.com/yourusername/file-organizer-bot.git\](https://github.com/yourusername/file-organizer-bot.git) cd file-organizer-bot Configure EnvironmentCreate a .env file in the root directory. You can copy the example below.# Create a .env file touch .env Build and RunOption A: Local (SQLite)# Enables CGO for SQLite (required) export CGO\_ENABLED=1 export TELEGRAM\_TOKEN="your\_token" export DB\_TYPE="sqlite" go run main.go Option B: Production (PostgreSQL + Redis)go build -o filebot ./filebot ⚙️ ConfigurationThe bot is configured entirely via environment variables.

Variable

Required

Description

Default / Example

`TELEGRAM_TOKEN`

✅ Yes

The API token provided by BotFather.

`123456:ABC-Def...`

`DB_TYPE`

❌ No

Database driver to use.

`sqlite` (default) or `postgres`

`DATABASE_URL`

⚠️ Conditional

Connection string or file path.

`bot.db` or `postgres://user:pass@host:5432/db`

`REDIS_URL`

❌ No

Redis connection string for session caching. If omitted, in-memory storage is used.

`redis://localhost:6379/0`

🕹 Usage Guide1. Uploading FilesSimply send or forward any file (Document, Video, Audio, Photo) to the bot.The bot will calculate the SHA-256 hash.It will check for duplicates.It will confirm storage with a reply.2. Browsing FilesSend the command /start to open the main menu.Select a Category (e.g., 🖼 Images, 🎥 Videos).Select an Extension (e.g., .jpg, .mp4).Select the First Letter of the filename (e.g., A, B, C).Click the file name to download it.3. Search ModeSend /search or simply type a query.Supported Filters:Name: name:query (or just type the word)Size: size:>100mb, size:<50kb, size:1gbDate: date:YYYY-MM-DD (files uploaded on or after)Examples:Find large PDFs:name:pdf size:>50mbFind recent videos:size:>100mb date:2023-01-01🏗 ArchitectureThe project follows a clean, layered architecture:handlers/: Entry points for Telegram events. Manages UI flow and user input.services/: Business logic, including Search Parsing and Session Management.database/: Interface-driven storage layer.store.go: Defines the Storage interface.postgres.go: Production implementation.sqlite.go: Local/Embedded implementation.ui/: Dynamic menu generation and pagination logic.models/: Domain structs (File, User, SearchParams).🧪 DevelopmentRunning TestsThe project includes unit tests for the handlers and logic services.# Run all tests with verbose output go test -v ./... Cross-CompilationIf you are deploying to a different architecture (e.g., Raspberry Pi) using SQLite, ensure CGO is enabled for the target.# Example for ARM64 Linux CGO\_ENABLED=1 GOOS=linux GOARCH=arm64 CC=aarch64-linux-gnu-gcc go build -o bot-arm64 📄 LicenseThis project is licensed under the MIT License - see the LICENSE file for details.
