package services

import (
	"bot/models"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	// Updated regex to support decimals (e.g., 1.5mb)
	sizeRegex = regexp.MustCompile(`size:(>|<)?(\d+(?:\.\d+)?)(kb|mb|gb)?`)
	dateRegex = regexp.MustCompile(`date:(\d{4}-\d{2}-\d{2})`)
	nameRegex = regexp.MustCompile(`name:([^\s]+)`)
)

// ParseSearchQuery converts a raw string into structured SearchParams
func ParseSearchQuery(query string) models.SearchParams {
	params := models.SearchParams{}
	query = strings.ToLower(query)

	// 1. Parse Size (size:>1.5mb)
	if match := sizeRegex.FindStringSubmatch(query); len(match) > 0 {
		op := match[1]   // > or <
		valStr := match[2]
		unit := match[3] // kb, mb, gb

		val, _ := strconv.ParseFloat(valStr, 64)
		
		var multiplier float64 = 1
		switch unit {
		case "kb":
			multiplier = 1024
		case "mb":
			multiplier = 1024 * 1024
		case "gb":
			multiplier = 1024 * 1024 * 1024
		}

		bytes := int64(val * multiplier)

		if op == ">" {
			params.SizeMin = &bytes
		} else if op == "<" {
			params.SizeMax = &bytes
		} else {
			// Approx match (range) logic: exact match implies a small window, 
			// but for simplicity, we treat "size:10mb" as "up to 10mb" in this implementation
			// or we could define a min/max range around it.
			params.SizeMax = &bytes
		}
		query = strings.Replace(query, match[0], "", 1)
	}

	// 2. Parse Date (date:2023-01-01)
	if match := dateRegex.FindStringSubmatch(query); len(match) > 0 {
		if t, err := time.Parse("2006-01-02", match[1]); err == nil {
			params.DateFrom = &t 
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
