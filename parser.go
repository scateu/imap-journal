package main

import (
	"fmt"
	"strconv"
	"strings"
)

// parseListArgs parses LIST/LSUB arguments: reference mailbox-pattern
// Example: "" "*" or "" "%" or "" "Drafts"
func parseListArgs(args string) (ref, pattern string) {
	ref, rest := parseIMAPString(args)
	pattern, _ = parseIMAPString(strings.TrimSpace(rest))
	return ref, pattern
}

// parseIMAPString parses a quoted string or atom from IMAP arguments
func parseIMAPString(s string) (value, rest string) {
	s = strings.TrimSpace(s)
	if len(s) == 0 {
		return "", ""
	}

	if s[0] == '"' {
		// Quoted string
		end := 1
		for end < len(s) {
			if s[end] == '\\' && end+1 < len(s) {
				end += 2
				continue
			}
			if s[end] == '"' {
				return s[1:end], s[end+1:]
			}
			end++
		}
		return s[1:], ""
	}

	// Atom - read until space or paren
	end := 0
	for end < len(s) && s[end] != ' ' && s[end] != '(' && s[end] != ')' {
		end++
	}
	return s[:end], s[end:]
}

// parseMailboxName extracts mailbox name from SELECT/EXAMINE args
func parseMailboxName(args string) string {
	name, _ := parseIMAPString(strings.TrimSpace(args))
	return normalizeMailboxName(name)
}

// normalizeMailboxName normalizes common mailbox name variants
func normalizeMailboxName(name string) string {
	lower := strings.ToLower(name)
	switch lower {
	case "inbox":
		return "INBOX"
	case "drafts", "draft", "[gmail]/drafts":
		return "Drafts"
	case "sent", "sent messages", "[gmail]/sent mail":
		return "Sent"
	case "trash", "deleted messages", "[gmail]/trash", "[gmail]/bin":
		return "Trash"
	default:
		return name
	}
}

// parseStatusArgs parses STATUS arguments: mailbox (item1 item2 ...)
func parseStatusArgs(args string) (mailbox string, items []string) {
	mailbox, rest := parseIMAPString(strings.TrimSpace(args))
	mailbox = normalizeMailboxName(mailbox)

	rest = strings.TrimSpace(rest)
	if len(rest) > 0 && rest[0] == '(' {
		end := strings.Index(rest, ")")
		if end < 0 {
			end = len(rest)
		}
		inner := rest[1:end]
		items = strings.Fields(inner)
	}
	return mailbox, items
}

// parseAppendArgs parses APPEND arguments:
// mailbox [flags] [date] {size} or mailbox [flags] [date] {size+}
func parseAppendArgs(args string) (mailbox string, size int, err error) {
	mailbox, rest := parseIMAPString(strings.TrimSpace(args))
	mailbox = normalizeMailboxName(mailbox)

	rest = strings.TrimSpace(rest)

	// Find the literal size specification {N} or {N+}
	braceStart := strings.LastIndex(rest, "{")
	braceEnd := strings.LastIndex(rest, "}")
	if braceStart < 0 || braceEnd < 0 || braceEnd <= braceStart {
		return mailbox, 0, fmt.Errorf("missing literal size")
	}

	sizeStr := rest[braceStart+1 : braceEnd]
	sizeStr = strings.TrimSuffix(sizeStr, "+") // Handle LITERAL+ extension

	size, err = strconv.Atoi(sizeStr)
	if err != nil {
		return mailbox, 0, fmt.Errorf("invalid literal size: %v", err)
	}

	return mailbox, size, nil
}

// matchesPattern matches IMAP LIST patterns (* and %)
func matchesPattern(pattern, name string) bool {
	if pattern == "*" || pattern == "%" {
		return true
	}

	// Simple wildcard matching
	return imapGlob(pattern, name)
}

func imapGlob(pattern, name string) bool {
	pi, ni := 0, 0
	pLen, nLen := len(pattern), len(name)

	for pi < pLen {
		if pattern[pi] == '*' {
			// * matches everything including hierarchy delimiter
			pi++
			if pi >= pLen {
				return true
			}
			for ni <= nLen {
				if imapGlob(pattern[pi:], name[ni:]) {
					return true
				}
				if ni < nLen {
					ni++
				} else {
					break
				}
			}
			return false
		} else if pattern[pi] == '%' {
			// % matches everything except hierarchy delimiter
			pi++
			if pi >= pLen {
				// Rest of name must not contain /
				return !strings.Contains(name[ni:], "/")
			}
			for ni < nLen && name[ni] != '/' {
				if imapGlob(pattern[pi:], name[ni:]) {
					return true
				}
				ni++
			}
			return imapGlob(pattern[pi:], name[ni:])
		} else {
			if ni >= nLen {
				return false
			}
			// Case-insensitive for INBOX
			pc := pattern[pi]
			nc := name[ni]
			if pc >= 'A' && pc <= 'Z' {
				pc = pc + 32
			}
			if nc >= 'A' && nc <= 'Z' {
				nc = nc + 32
			}
			if pc != nc {
				return false
			}
			pi++
			ni++
		}
	}
	return ni >= nLen
}
