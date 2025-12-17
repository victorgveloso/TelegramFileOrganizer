package ui

import (
	"fmt"
	"math"

	"gopkg.in/telebot.v3"
)

const (
	ItemsPerPage = 10
	RowWidth     = 2
)

// MenuBuilder constructs Telegram Inline Keyboards
type MenuBuilder struct {
	Bot *telebot.Bot
}

func NewMenuBuilder(b *telebot.Bot) *MenuBuilder {
	return &MenuBuilder{Bot: b}
}

// Paginate generates a keyboard for a list of items with pagination
// callbackPrefix: e.g., "browse:img:png:A" -> Result: "browse:img:png:A:<page>"
func (m *MenuBuilder) Paginate(
	items []telebot.Btn,
	page int,
	totalItems int,
	callbackPrefix string,
	backBtn *telebot.Btn,
) *telebot.ReplyMarkup {
	
	rows := []telebot.Row{}
	markup := m.Bot.NewMarkup()

	// 1. Calculate pagination bounds
	totalPages := int(math.Ceil(float64(totalItems) / float64(ItemsPerPage)))
	if page < 1 { page = 1 }
	if page > totalPages && totalPages > 0 { page = totalPages }

	// 2. Grid Construction
	// Since 'items' passed in are usually pre-sliced or just buttons, 
	// we construct rows based on RowWidth
	currentGrid := []telebot.Btn{}
	for _, btn := range items {
		currentGrid = append(currentGrid, btn)
		if len(currentGrid) == RowWidth {
			rows = append(rows, markup.Row(currentGrid...))
			currentGrid = []telebot.Btn{}
		}
	}
	if len(currentGrid) > 0 {
		rows = append(rows, markup.Row(currentGrid...))
	}

	// 3. Navigation Row
	navRow := []telebot.Btn{}
	
	if page > 1 {
		btnPrev := markup.Data(fmt.Sprintf("← %d", page-1), fmt.Sprintf("%s:%d", callbackPrefix, page-1))
		navRow = append(navRow, btnPrev)
	}
	
	// Indicator (Non-clickable usually, or refresh)
	btnIndicator := markup.Data(fmt.Sprintf("%d / %d", page, totalPages), "noop")
	navRow = append(navRow, btnIndicator)

	if page < totalPages {
		btnNext := markup.Data(fmt.Sprintf("%d →", page+1), fmt.Sprintf("%s:%d", callbackPrefix, page+1))
		navRow = append(navRow, btnNext)
	}
	
	rows = append(rows, markup.Row(navRow...))

	// 4. Back Button
	if backBtn != nil {
		rows = append(rows, markup.Row(*backBtn))
	}

	markup.Inline(rows...)
	return markup
}

// Helper to create category buttons
func (m *MenuBuilder) MainCategories() *telebot.ReplyMarkup {
	markup := m.Bot.NewMarkup()
	
	// Short codes: b:type
	btnImg := markup.Data("🖼 Images", "b:image")
	btnVid := markup.Data("🎥 Videos", "b:video")
	btnAud := markup.Data("🎵 Audio", "b:audio")
	btnDoc := markup.Data("📄 Docs", "b:document")
	btnExe := markup.Data("💾 Exec", "b:executable")
	btnArc := markup.Data("📦 Zip", "b:archive")

	markup.Inline(
		markup.Row(btnImg, btnVid),
		markup.Row(btnAud, btnDoc),
		markup.Row(btnExe, btnArc),
	)
	return markup
}
