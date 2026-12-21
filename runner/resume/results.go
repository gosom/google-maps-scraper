package resume

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gosom/google-maps-scraper/gmaps"
)

// IdentitySet tracks exact place identities across results.
type IdentitySet = gmaps.IdentitySet

// NewIdentitySet creates an empty result identity set.
func NewIdentitySet() *IdentitySet {
	return gmaps.NewIdentitySet()
}

// EntryIdentity returns the original unprefixed key for callers of the resume API.
//
// Deprecated: use entry.Identity for new comparisons.
func EntryIdentity(entry *gmaps.Entry) string {
	if entry != nil {
		for _, value := range []string{entry.PlaceID, entry.Cid, entry.DataID, entry.Link} {
			if key := strings.TrimSpace(value); key != "" {
				return key
			}
		}
	}

	return ""
}

// LoadResultIdentities reads existing CSV or JSONL results into an IdentitySet.
func LoadResultIdentities(path string, jsonl bool) (*IdentitySet, error) {
	ids, err := loadResultIdentities(path, jsonl)
	if err == nil || !hasIncompleteTrailingRecord(path) {
		return ids, err
	}

	if err := truncateIncompleteTrailingRecord(path); err != nil {
		return nil, fmt.Errorf("repair incomplete result record: %w", err)
	}

	return loadResultIdentities(path, jsonl)
}

func loadResultIdentities(path string, jsonl bool) (*IdentitySet, error) {
	ids := NewIdentitySet()

	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ids, nil
		}

		return nil, err
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		return nil, err
	}

	if info.Size() == 0 {
		return ids, nil
	}

	if jsonl {
		return ids, loadJSONLIdentities(f, ids)
	}

	return ids, loadCSVIdentities(f, ids)
}

func hasIncompleteTrailingRecord(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil || len(data) == 0 {
		return false
	}

	return data[len(data)-1] != '\n'
}

func truncateIncompleteTrailingRecord(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}

	lastNewline := strings.LastIndexByte(string(data), '\n')
	if lastNewline < 0 {
		lastNewline = 0
	} else {
		lastNewline++
	}

	file, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}

	if err := file.Truncate(int64(lastNewline)); err != nil {
		_ = file.Close()
		return err
	}

	return file.Close()
}

func loadJSONLIdentities(r io.Reader, ids *IdentitySet) error {
	dec := json.NewDecoder(r)

	for {
		var entry gmaps.Entry
		if err := dec.Decode(&entry); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}

			return fmt.Errorf("parse JSONL result: %w", err)
		}

		ids.AddEntry(&entry)
	}

	return nil
}

func loadCSVIdentities(r io.Reader, ids *IdentitySet) error {
	reader := csv.NewReader(r)

	headers, err := reader.Read()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil
		}

		return fmt.Errorf("read CSV header: %w", err)
	}

	indexes := map[string]int{}
	for i, header := range headers {
		indexes[strings.TrimSpace(header)] = i
	}

	for {
		row, err := reader.Read()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}

			return fmt.Errorf("read CSV row: %w", err)
		}

		value := func(name string) string {
			if i, ok := indexes[name]; ok {
				return row[i]
			}

			return ""
		}

		ids.AddEntry(&gmaps.Entry{
			PlaceID: value("place_id"), DataID: value("data_id"),
			Cid: value("cid"), Link: value("link"),
		})
	}

	return nil
}
