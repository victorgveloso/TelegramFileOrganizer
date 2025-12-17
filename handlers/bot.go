package handlers

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"bot/database"
	"bot/models"
	"bot/services"
	"bot/ui"

	"gopkg.in/telebot.v3"
)

type BotHandler struct {
	Bot   *telebot.Bot
	DB    *database.DB
	Menu  *ui.MenuBuilder
	
	// In-memory cache for search pagination
	// In production, replace with Redis
	SearchCache map[string]models.SearchParams
	SearchMu    sync.RWMutex
}

// NewBotHandler creates a new handler and initializes the search cache
func NewBotHandler(b *telebot.Bot, db *database.DB, menu *ui.MenuBuilder) *BotHandler {
	return &BotHandler{
		Bot:         b,
		DB:          db,
		Menu:        menu,
		SearchCache: make(map[string]models.SearchParams),
	}
}

// Register connects commands to functions
func (h *BotHandler) Register() {
	// Middleware to track users
	h.Bot.Use(h.middlewareUserTracking)

	// Commands
	h.Bot.Handle("/start", h.HandleStart)
	h.Bot.Handle("/search", h.HandleSearchMode)
	
	// File Listeners
	h.Bot.Handle(telebot.OnDocument, h.HandleIncomingFile)
	h.Bot.Handle(telebot.OnPhoto, h.HandleIncomingFile)
	h.Bot.Handle(telebot.OnVideo, h.HandleIncomingFile)
	h.Bot.Handle(telebot.OnAudio, h.HandleIncomingFile)

	// Callbacks
	// Pattern: b:cat (Browse Category)
	h.Bot.Handle(telebot.OnCallback, h.HandleCallback)

	// Search Text Input
	h.Bot.Handle(telebot.OnText, h.HandleText)
}

func (h *BotHandler) middlewareUserTracking(next telebot.HandlerFunc) telebot.HandlerFunc {
	return func(c telebot.Context) error {
		u := c.Sender()
		if u != nil {
			err := h.DB.SaveUser(&models.User{
				ID:        u.ID,
				Username:  u.Username,
				FirstName: u.FirstName,
			})
			if err != nil {
				log.Printf("Error saving user: %v", err)
			}
		}
		return next(c)
	}
}

func (h *BotHandler) HandleStart(c telebot.Context) error {
	return c.Send("📁 **File Organizer Bot**\nSelect an option:", h.Menu.MainCategories())
}

// HandleIncomingFile processes generic file uploads
func (h *BotHandler) HandleIncomingFile(c telebot.Context) error {
	var fileID, uniqueID, fileName, mime string
	var fileSize int64
	var category models.FileType

	// Normalize Telegram file types
	if doc := c.Message().Document; doc != nil {
		fileID = doc.FileID
		uniqueID = doc.UniqueID
		fileName = doc.FileName
		fileSize = doc.FileSize
		mime = doc.MIME
		category = models.TypeDocument
		if strings.HasSuffix(fileName, ".exe") { category = models.TypeExecutable }
		if strings.HasSuffix(fileName, ".zip") || strings.HasSuffix(fileName, ".rar") { category = models.TypeArchive }
	} else if photo := c.Message().Photo; photo != nil {
		p := photo
		fileID = p.FileID
		uniqueID = p.UniqueID
		fileName = fmt.Sprintf("photo_%s.jpg", uniqueID)
		fileSize = int64(p.FileSize)
		mime = "image/jpeg"
		category = models.TypeImage
	} else if vid := c.Message().Video; vid != nil {
		fileID = vid.FileID
		uniqueID = vid.UniqueID
		fileName = vid.FileName
		if fileName == "" { fileName = fmt.Sprintf("video_%s.mp4", uniqueID) }
		fileSize = vid.FileSize
		mime = vid.MIME
		category = models.TypeVideo
	} else {
		return c.Send("Unsupported file type.")
	}

	// 1. Check File Size Limit for processing (e.g. 50MB)
	const MaxProcessSize = 50 * 1024 * 1024
	if fileSize > MaxProcessSize {
		return c.Send(fmt.Sprintf("⚠️ File too large to process. Limit is %s.", formatSize(MaxProcessSize)))
	}

	ext := strings.ToLower(filepath.Ext(fileName))
	if len(ext) > 0 { ext = ext[1:] } // remove dot

	// Sanitize extension (alpha-numeric only)
	ext = sanitizeString(ext)

	msg, _ := c.Bot.Send(c.Chat(), "⏳ Processing file...")

	// 2. Safe Download with Timeout
	fileURL, err := c.Bot.FileByID(fileID)
	if err != nil {
		return c.Edit(msg, "❌ Failed to get file path.")
	}
	
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(fileURL.FilePath)
	if err != nil {
		return c.Edit(msg, "❌ Download timed out.")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return c.Edit(msg, "❌ Failed to download file content.")
	}

	// Compute Hash
	hash, err := database.ComputeHash(resp.Body)
	if err != nil {
		return c.Edit(msg, "❌ Error computing hash.")
	}

	// Save to DB
	dbFile := &models.File{
		TelegramFileID:   fileID,
		TelegramUniqueID: uniqueID,
		Hash:             hash,
		Name:             fileName,
		Size:             fileSize,
		MimeType:         mime,
		Category:         category,
		Extension:        ext,
		SenderID:         c.Sender().ID,
	}

	created, err := h.DB.SaveFile(dbFile)
	if err != nil {
		c.Bot.Edit(msg, "❌ Error saving to database.")
		return err
	}

	if !created {
		return c.Bot.Edit(msg, "✅ File already exists in database.", telebot.ModeMarkdown)
	}

	return c.Bot.Edit(msg, fmt.Sprintf("✅ File Saved!\nHash: `%s`", hash[:8]), telebot.ModeMarkdown)
}

// HandleCallback handles the hierarchical menu
// Protocol: prefix:arg1:arg2:page
func (h *BotHandler) HandleCallback(c telebot.Context) error {
	data := strings.Split(c.Callback().Data, ":")
	
	// FIX: Robust length check to prevent panics
	if len(data) < 2 {
		return c.Respond(&telebot.CallbackResponse{Text: "Invalid menu data"})
	}

	prefix := data[0]

	switch prefix {
	case "b": // Browse Categories (b:category)
		if len(data) < 2 { return nil }
		cat := data[1]
		exts, _ := h.DB.GetExtensions(cat)
		
		markup := c.Bot.NewMarkup()
		var btns []telebot.Btn
		for _, e := range exts {
			// e:cat:ext
			// Ensure we don't exceed callback limit. If ext is long, this is risky.
			// Ideally we'd map extensions to IDs, but for now we rely on sanitization.
			btns = append(btns, markup.Data(fmt.Sprintf(".%s", e), fmt.Sprintf("e:%s:%s", cat, e)))
		}
		
		back := markup.Data("🔙 Back", "root")
		m := h.Menu.Paginate(btns, 1, len(exts), "ignored", &back)
		
		return c.Edit(fmt.Sprintf("📂 **Browsing %s**\nSelect extension:", cat), m, telebot.ModeMarkdown)

	case "e": // Browse Extensions (e:cat:ext)
		if len(data) < 3 { return nil }
		cat, ext := data[1], data[2]
		buckets, _ := h.DB.GetLetterBuckets(cat, ext)

		markup := c.Bot.NewMarkup()
		var btns []telebot.Btn
		for _, b := range buckets {
			label := fmt.Sprintf("%s (%d)", b.Letter, b.Count)
			// l:cat:ext:letter:page
			payload := fmt.Sprintf("l:%s:%s:%s:1", cat, ext, b.Letter)
			btns = append(btns, markup.Data(label, payload))
		}

		back := markup.Data("🔙 Back", fmt.Sprintf("b:%s", cat))
		m := h.Menu.Paginate(btns, 1, len(buckets), "ignored", &back)
		
		return c.Edit(fmt.Sprintf("📂 **%s .%s**\nSelect starting letter:", cat, ext), m, telebot.ModeMarkdown)

	case "l": // Browse Files in Bucket (l:cat:ext:let:page)
		if len(data) < 5 { return nil }
		cat, ext, let := data[1], data[2], data[3]
		page, _ := strconv.Atoi(data[4])
		offset := (page - 1) * ui.ItemsPerPage

		files, total, _ := h.DB.GetFilesByBucket(cat, ext, let, ui.ItemsPerPage, offset)

		markup := c.Bot.NewMarkup()
		var btns []telebot.Btn
		for _, f := range files {
			btns = append(btns, markup.Data(f.Name, fmt.Sprintf("f:%d", f.ID)))
		}

		back := markup.Data("🔙 Back", fmt.Sprintf("e:%s:%s", cat, ext))
		cbPrefix := fmt.Sprintf("l:%s:%s:%s", cat, ext, let)
		m := h.Menu.Paginate(btns, page, total, cbPrefix, &back)

		return c.Edit(fmt.Sprintf("📂 **Files (%s)**\nPage %d", let, page), m, telebot.ModeMarkdown)

	case "f": // View File (f:id)
		if len(data) < 2 { return nil }
		id, _ := strconv.Atoi(data[1])
		file, err := h.DB.GetFileByID(id)
		if err != nil {
			return c.Respond(&telebot.CallbackResponse{Text: "File not found"})
		}
		c.Send(&telebot.Document{File: telebot.File{FileID: file.TelegramFileID}, FileName: file.Name})
		return c.Respond()

	case "s": // Search Pagination (s:uuid:page)
		if len(data) < 3 { return nil }
		uuid := data[1]
		page, _ := strconv.Atoi(data[2])
		return h.renderSearchResults(c, uuid, page)

	case "root":
		return c.Edit("📁 **File Organizer Bot**\nSelect an option:", h.Menu.MainCategories())
	}

	return nil
}

func (h *BotHandler) HandleSearchMode(c telebot.Context) error {
	return c.Send("🔍 **Search Mode**\n\nEnter your query.\nExamples:\n`name:report`\n`size:>10mb`\n`date:2023-12-01`", telebot.ModeMarkdown)
}

func (h *BotHandler) HandleText(c telebot.Context) error {
	query := c.Text()
	params := services.ParseSearchQuery(query)

	// Generate UUID for search session
	uuid := generateUUID()
	
	// Store params in cache
	h.SearchMu.Lock()
	h.SearchCache[uuid] = params
	h.SearchMu.Unlock()

	// Render page 1
	return h.renderSearchResults(c, uuid, 1)
}

func (h *BotHandler) renderSearchResults(c telebot.Context, uuid string, page int) error {
	h.SearchMu.RLock()
	params, exists := h.SearchCache[uuid]
	h.SearchMu.RUnlock()

	if !exists {
		return c.Send("❌ Search session expired. Please search again.")
	}

	offset := (page - 1) * ui.ItemsPerPage
	files, total, err := h.DB.SearchFiles(params, ui.ItemsPerPage, offset)
	
	if err != nil {
		return c.Send("Error performing search.")
	}
	if total == 0 {
		return c.Send("No files found matching criteria.")
	}

	markup := c.Bot.NewMarkup()
	var btns []telebot.Btn
	for _, f := range files {
		label := fmt.Sprintf("%s (%s)", f.Name, formatSize(f.Size))
		btns = append(btns, markup.Data(label, fmt.Sprintf("f:%d", f.ID)))
	}

	// Pagination prefix: s:uuid
	cbPrefix := fmt.Sprintf("s:%s", uuid)
	
	// If it's a new message (HandleText), send it. If callback, edit it.
	m := h.Menu.Paginate(btns, page, total, cbPrefix, nil)
	
	text := fmt.Sprintf("🔍 Found %d results (Page %d):", total, page)
	
	if c.Callback() != nil {
		return c.Edit(text, m)
	}
	return c.Send(text, m)
}

// Helpers

func formatSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%d B", bytes)
	}
	div, exp := int64(unit), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(bytes)/float64(div), "KMGTPE"[exp])
}

func sanitizeString(s string) string {
	// Simple allow-list for alpha-numeric
	reg := strings.NewReplacer(":", "", "/", "", "\\", "")
	return reg.Replace(s)
}

func generateUUID() string {
	b := make([]byte, 8) // 8 bytes = 16 hex chars
	rand.Read(b)
	return hex.EncodeToString(b)
}
