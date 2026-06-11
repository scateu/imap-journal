package main

import (
	"fmt"
	"os"
	"strings"
	"sync"
	"time"
)

type Journal struct {
	path string
	mu   sync.Mutex
}

func NewJournal(path string) (*Journal, error) {
	// Ensure the file is writable by doing a test open
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return nil, fmt.Errorf("cannot open journal file %s: %v", path, err)
	}
	f.Close()

	return &Journal{path: path}, nil
}

// Append writes a journal entry in Org-mode format
// Format: **** [2026-06-11 Thu 09:11] Subject\nBody\n
func (j *Journal) Append(t time.Time, subject, body string) error {
	j.mu.Lock()
	defer j.mu.Unlock()

	// Format timestamp in Org-mode style
	timestamp := formatOrgTimestamp(t)

	// Clean up subject and body
	subject = strings.TrimSpace(subject)
	body = strings.TrimSpace(body)

	// Build the entry
	var entry strings.Builder
	entry.WriteString(fmt.Sprintf("**** %s %s\n", timestamp, subject))
	if body != "" {
		// Indent body or just append as-is
		entry.WriteString(body)
		entry.WriteString("\n")
	}

	// Append to file
	f, err := os.OpenFile(j.path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("cannot open journal file: %v", err)
	}
	defer f.Close()

	_, err = f.WriteString(entry.String())
	if err != nil {
		return fmt.Errorf("cannot write to journal file: %v", err)
	}

	return nil
}

// formatOrgTimestamp formats time as [2006-01-02 Mon 15:04]
func formatOrgTimestamp(t time.Time) string {
	weekday := t.Format("Mon")
	return fmt.Sprintf("[%04d-%02d-%02d %s %02d:%02d]",
		t.Year(), t.Month(), t.Day(),
		weekday,
		t.Hour(), t.Minute())
}
