package handlers

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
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
	Bot      *telebot.Bot
	Store    database.Storage
	Sessions services.SessionStore
	Menu     *ui.MenuBuilder
	
	// Mutex for any internal state if needed later
	mu sync.Mutex
}

func NewBotHandler(b *telebot.Bot, store database.Storage, sessions services.SessionStore, menu *ui.MenuBuilder) *BotHandler {
	return &BotHandler{
		Bot:      b,
		Store:    store,
		Sessions: sessions,
		Menu:     menu,
	}
}

func (h *BotHandler) Register() {
	h.Bot.Use(h.middlewareUserTracking)
	h.Bot.Handle("/start", h.HandleStart)
	h.Bot.Handle("/search", h.HandleSearchMode)
	h.Bot.Handle(telebot.OnDocument, h.HandleIncomingFile)
	h.Bot.Handle(telebot.OnPhoto, h.HandleIncomingFile)
	h.Bot.Handle(telebot.OnVideo, h.HandleIncomingFile)
	h.Bot.Handle(telebot.OnAudio, h.HandleIncomingFile)
	h.Bot.Handle(telebot.OnCallback, h.HandleCallback)
	h.Bot.Handle(telebot.OnText, h.HandleText)
}

func (h *BotHandler) middlewareUserTracking(next telebot.HandlerFunc) telebot.HandlerFunc {
	return func(c telebot.Context) error {
		u := c.Sender()
		if u != nil {
			err := h.Store.SaveUser(&models.User{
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

func (h *BotHandler) HandleIncomingFile(c telebot.Context) error {
	var fileID, uniqueID, fileName, mime string
	var fileSize int64
	var category models.FileType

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

	const MaxProcessSize = 50 * 1024 * 1024
	if fileSize > MaxProcessSize {
		return c.Send(fmt.Sprintf("⚠️ File too large to process. Limit is %s.", formatSize(MaxProcessSize)))
	}

	ext := strings.ToLower(filepath.Ext(fileName))
	if len(ext) > 0 { ext = ext[1:] }
	ext = sanitizeString(ext)

	// Send initial status
	msg, err := h.Bot.Send(c.Chat(), "⏳ Processing file...")
	if err != nil {
		return err
	}

	// 1. Get File Path
	fileURL, err := h.Bot.FileByID(fileID)
	if err != nil {
		_, editErr := h.Bot.Edit(msg, "❌ Failed to get file path.")
		return editErr
	}
	
	// 2. Download
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(fileURL.FilePath)
	if err != nil {
		_, editErr := h.Bot.Edit(msg, "❌ Download timed out.")
		return editErr
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		_, editErr := h.Bot.Edit(msg, "❌ Failed to download file content.")
		return editErr
	}

	// 3. Compute Hash
	hasher := sha256.New()
	if _, err := io.Copy(hasher, resp.Body); err != nil {
		_, editErr := h.Bot.Edit(msg, "❌ Error computing hash.")
		return editErr
	}
	hash := hex.EncodeToString(hasher.Sum(nil))

	// 4. Save to DB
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

	created, err := h.Store.SaveFile(dbFile)
	if err != nil {
		h.Bot.Edit(msg, "❌ Error saving to database.")
		log.Println(err)
		return err
	}

	if !created {
		_, editErr := h.Bot.Edit(msg, "✅ File already exists in database.", telebot.ModeMarkdown)
		return editErr
	}

	_, editErr := h.Bot.Edit(msg, fmt.Sprintf("✅ File Saved!\nHash: `%s`", hash[:8]), telebot.ModeMarkdown)
	return editErr
}

func (h *BotHandler) HandleCallback(c telebot.Context) error {
	data := strings.Split(c.Callback().Data, ":")
	if len(data) < 2 {
		return c.Respond(&telebot.CallbackResponse{Text: "Invalid menu data"})
	}

	prefix := data[0]

	switch prefix {
	case "b":
		if len(data) < 2 { return nil }
		cat := data[1]
		exts, _ := h.Store.GetExtensions(cat)
		
		markup := h.Bot.NewMarkup()
		var btns []telebot.Btn
		for _, e := range exts {
			btns = append(btns, markup.Data(fmt.Sprintf(".%s", e), fmt.Sprintf("e:%s:%s", cat, e)))
		}
		back := markup.Data("🔙 Back", "root")
		m := h.Menu.Paginate(btns, 1, len(exts), "ignored", &back)
		return c.Edit(fmt.Sprintf("📂 **Browsing %s**\nSelect extension:", cat), m, telebot.ModeMarkdown)

	case "e":
		if len(data) < 3 { return nil }
		cat, ext := data[1], data[2]
		buckets, _ := h.Store.GetLetterBuckets(cat, ext)

		markup := h.Bot.NewMarkup()
		var btns []telebot.Btn
		for _, b := range buckets {
			label := fmt.Sprintf("%s (%d)", b.Letter, b.Count)
			payload := fmt.Sprintf("l:%s:%s:%s:1", cat, ext, b.Letter)
			btns = append(btns, markup.Data(label, payload))
		}
		back := markup.Data("🔙 Back", fmt.Sprintf("b:%s", cat))
		m := h.Menu.Paginate(btns, 1, len(buckets), "ignored", &back)
		return c.Edit(fmt.Sprintf("📂 **%s .%s**\nSelect starting letter:", cat, ext), m, telebot.ModeMarkdown)

	case "l":
		if len(data) < 5 { return nil }
		cat, ext, let := data[1], data[2], data[3]
		page, _ := strconv.Atoi(data[4])
		offset := (page - 1) * ui.ItemsPerPage

		files, total, _ := h.Store.GetFilesByBucket(cat, ext, let, ui.ItemsPerPage, offset)

		markup := h.Bot.NewMarkup()
		var btns []telebot.Btn
		for _, f := range files {
			btns = append(btns, markup.Data(f.Name, fmt.Sprintf("f:%d", f.ID)))
		}
		back := markup.Data("🔙 Back", fmt.Sprintf("e:%s:%s", cat, ext))
		cbPrefix := fmt.Sprintf("l:%s:%s:%s", cat, ext, let)
		m := h.Menu.Paginate(btns, page, total, cbPrefix, &back)
		return c.Edit(fmt.Sprintf("📂 **Files (%s)**\nPage %d", let, page), m, telebot.ModeMarkdown)

	case "f":
		if len(data) < 2 { return nil }
		id, _ := strconv.Atoi(data[1])
		file, err := h.Store.GetFileByID(id)
		if err != nil {
			return c.Respond(&telebot.CallbackResponse{Text: "File not found"})
		}
		c.Send(&telebot.Document{File: telebot.File{FileID: file.TelegramFileID}, FileName: file.Name})
		return c.Respond()

	case "s":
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

	uuid := generateUUID()
	h.Sessions.Set(uuid, params) 

	return h.renderSearchResults(c, uuid, 1)
}

func (h *BotHandler) renderSearchResults(c telebot.Context, uuid string, page int) error {
	params, exists := h.Sessions.Get(uuid) 
	if !exists {
		return c.Send("❌ Search session expired. Please search again.")
	}

	offset := (page - 1) * ui.ItemsPerPage
	files, total, err := h.Store.SearchFiles(params, ui.ItemsPerPage, offset)
	
	if err != nil {
		return c.Send("Error performing search.")
	}
	if total == 0 {
		return c.Send("No files found matching criteria.")
	}

	markup := h.Bot.NewMarkup()
	var btns []telebot.Btn
	for _, f := range files {
		label := fmt.Sprintf("%s (%s)", f.Name, formatSize(f.Size))
		btns = append(btns, markup.Data(label, fmt.Sprintf("f:%d", f.ID)))
	}

	cbPrefix := fmt.Sprintf("s:%s", uuid)
	m := h.Menu.Paginate(btns, page, total, cbPrefix, nil)
	
	text := fmt.Sprintf("🔍 Found %d results (Page %d):", total, page)
	
	if c.Callback() != nil {
		return c.Edit(text, m)
	}
	return c.Send(text, m)
}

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
	reg := strings.NewReplacer(":", "", "/", "", "\\", "")
	return reg.Replace(s)
}

func generateUUID() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}
