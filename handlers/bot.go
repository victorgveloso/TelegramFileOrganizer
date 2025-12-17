package handlers

import (
	"fmt"
	"log"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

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
		// Photos have multiple sizes, take the largest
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

	ext := strings.ToLower(filepath.Ext(fileName))
	if len(ext) > 0 { ext = ext[1:] } // remove dot

	// Send status
	msg, _ := c.Bot.Send(c.Chat(), "⏳ Processing file...")

	// Download & Hash
	fileURL, err := c.Bot.FileByID(fileID)
	if err != nil {
		return err
	}
	
	// Stream download for hashing
	resp, err := http.Get(fileURL.FilePath)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	hash, err := database.ComputeHash(resp.Body)
	if err != nil {
		return err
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

	if err := h.DB.SaveFile(dbFile); err != nil {
		c.Bot.Edit(msg, "❌ Error saving file database.")
		return err
	}

	return c.Bot.Edit(msg, fmt.Sprintf("✅ File Saved!\nHash: `%s`", hash[:8]), telebot.ModeMarkdown)
}

// HandleCallback handles the hierarchical menu
// Protocol: prefix:arg1:arg2:page
func (h *BotHandler) HandleCallback(c telebot.Context) error {
	data := strings.Split(c.Callback().Data, ":")
	if len(data) == 0 { return nil }

	prefix := data[0]

	switch prefix {
	// Browse Categories (b:category)
	case "b": 
		cat := data[1]
		exts, _ := h.DB.GetExtensions(cat)
		
		markup := c.Bot.NewMarkup()
		var btns []telebot.Btn
		for _, e := range exts {
			// Link to Extensions: e:cat:ext
			btns = append(btns, markup.Data(fmt.Sprintf(".%s", e), fmt.Sprintf("e:%s:%s", cat, e)))
		}
		
		back := markup.Data("🔙 Back", "root")
		m := h.Menu.Paginate(btns, 1, len(exts), "ignored", &back) // Simple pagination needed if > 100 extensions
		
		return c.Edit(fmt.Sprintf("📂 **Browsing %s**\nSelect extension:", cat), m, telebot.ModeMarkdown)

	// Browse Extensions (e:cat:ext) -> Show Letter Buckets
	case "e":
		cat, ext := data[1], data[2]
		buckets, _ := h.DB.GetLetterBuckets(cat, ext)

		markup := c.Bot.NewMarkup()
		var btns []telebot.Btn
		for _, b := range buckets {
			// Link to Letters: l:cat:ext:letter:page
			label := fmt.Sprintf("%s (%d)", b.Letter, b.Count)
			payload := fmt.Sprintf("l:%s:%s:%s:1", cat, ext, b.Letter)
			btns = append(btns, markup.Data(label, payload))
		}

		back := markup.Data("🔙 Back", fmt.Sprintf("b:%s", cat))
		m := h.Menu.Paginate(btns, 1, len(buckets), "ignored", &back)
		
		return c.Edit(fmt.Sprintf("📂 **%s .%s**\nSelect starting letter:", cat, ext), m, telebot.ModeMarkdown)

	// Browse Files in Bucket (l:cat:ext:let:page)
	case "l":
		cat, ext, let := data[1], data[2], data[3]
		page, _ := strconv.Atoi(data[4])
		offset := (page - 1) * ui.ItemsPerPage

		files, total, _ := h.DB.GetFilesByBucket(cat, ext, let, ui.ItemsPerPage, offset)

		markup := c.Bot.NewMarkup()
		var btns []telebot.Btn
		for _, f := range files {
			// Link to File View: f:id
			btns = append(btns, markup.Data(f.Name, fmt.Sprintf("f:%d", f.ID)))
		}

		back := markup.Data("🔙 Back", fmt.Sprintf("e:%s:%s", cat, ext))
		// Pagination callback prefix needs to reconstruct state
		cbPrefix := fmt.Sprintf("l:%s:%s:%s", cat, ext, let)
		m := h.Menu.Paginate(btns, page, total, cbPrefix, &back)

		return c.Edit(fmt.Sprintf("📂 **Files (%s)**\nPage %d", let, page), m, telebot.ModeMarkdown)

	// View File (f:id)
	case "f":
		id, _ := strconv.Atoi(data[1])
		file, err := h.DB.GetFileByID(id)
		if err != nil {
			return c.Respond(&telebot.CallbackResponse{Text: "File not found"})
		}
		
		// Send the file
		c.Send(&telebot.Document{File: telebot.File{FileID: file.TelegramFileID}, FileName: file.Name})
		return c.Respond()

	case "root":
		return c.Edit("📁 **File Organizer Bot**\nSelect an option:", h.Menu.MainCategories())
	}

	return nil
}

func (h *BotHandler) HandleSearchMode(c telebot.Context) error {
	return c.Send("🔍 **Search Mode**\n\nEnter your query.\nExamples:\n`name:report`\n`size:>10mb`\n`date:2023-12-01`", telebot.ModeMarkdown)
}

func (h *BotHandler) HandleText(c telebot.Context) error {
	// Simple assumption: If text is sent, and it looks like a search query...
	query := c.Text()
	params := services.ParseSearchQuery(query)

	files, count, err := h.DB.SearchFiles(params, 10, 0)
	if err != nil {
		return c.Send("Error performing search.")
	}

	if count == 0 {
		return c.Send("No files found matching criteria.")
	}

	markup := c.Bot.NewMarkup()
	var btns []telebot.Btn
	for _, f := range files {
		btns = append(btns, markup.Data(fmt.Sprintf("%s (%s)", f.Name, formatSize(f.Size)), fmt.Sprintf("f:%d", f.ID)))
	}
	
	// Note: Pagination for search results is complex in stateless callbacks because we need to persist the search query.
	// For MVP, we show top 10 results. To paginate, we'd cache the query in Redis against a UUID and pass the UUID.
	
	rows := []telebot.Row{}
	for _, b := range btns {
		rows = append(rows, markup.Row(b))
	}
	markup.Inline(rows...)

	return c.Send(fmt.Sprintf("🔍 Found %d results:", count), markup)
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
