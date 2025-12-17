package services

import (
	"bot/models"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	sizeRegex = regexp.MustCompile(`size:(>|<)?(\d+)(kb|mb|gb)?`)
	dateRegex = regexp.MustCompile(`date:(\d{4}-\d{2}-\d{2})`)
	nameRegex = regexp.MustCompile(`name:([^\s]+)`)
)

// ParseSearchQuery converts a raw string into structured SearchParams
func ParseSearchQuery(query string) models.SearchParams {
	params := models.SearchParams{}
	query = strings.ToLower(query)

	// 1. Parse Size (size:>10mb)
	if match := sizeRegex.FindStringSubmatch(query); len(match) > 0 {
		op := match[1]   // > or <
		val, _ := strconv.ParseInt(match[2], 10, 64)
		unit := match[3] // kb, mb, gb

		bytes := val
		switch unit {
		case "kb":
			bytes *= 1024
		case "mb":
			bytes *= 1024 * 1024
		case "gb":
			bytes *= 1024 * 1024 * 1024
		}

		if op == ">" {
			params.SizeMin = &bytes
		} else if op == "<" {
			params.SizeMax = &bytes
		} else {
			// Approx match (range) logic could go here, defaulting to Max for now
			params.SizeMax = &bytes
		}
		query = strings.Replace(query, match[0], "", 1)
	}

	// 2. Parse Date (date:2023-01-01)
	if match := dateRegex.FindStringSubmatch(query); len(match) > 0 {
		if t, err := time.Parse("2006-01-02", match[1]); err == nil {
			params.DateFrom = &t // Simple logic: items from this date
		}
		query = strings.Replace(query, match[0], "", 1)
	}

	// 3. Parse explicit Name (name:foo)
	if match := nameRegex.FindStringSubmatch(query); len(match) > 0 {
		params.NameQuery = match[1]
		query = strings.Replace(query, match[0], "", 1)
	}

	// 4. Whatever is left is considered a name query
	cleanRemaining := strings.TrimSpace(query)
	if cleanRemaining != "" && params.NameQuery == "" {
		params.NameQuery = cleanRemaining
	}

	return params
}
