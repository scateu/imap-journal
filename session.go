package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net"
	"strings"
	"time"
)

// IMAP session states
const (
	stateNotAuthenticated = iota
	stateAuthenticated
	stateSelected
	stateLogout
)

// Mailbox definitions - we present a minimal set
var knownMailboxes = map[string]bool{
	"INBOX":  true,
	"Drafts": true,
	"Sent":   true,
	"Trash":  true,
}

type Session struct {
	conn       net.Conn
	reader     *bufio.Reader
	journal    *Journal
	state      int
	selected   string // currently selected mailbox
	tag        string // current command tag
}

func NewSession(conn net.Conn, journal *Journal) *Session {
	return &Session{
		conn:    conn,
		reader:  bufio.NewReaderSize(conn, 4096),
		journal: journal,
		state:   stateNotAuthenticated,
	}
}

func (s *Session) Serve() {
	defer s.conn.Close()
	s.conn.SetDeadline(time.Now().Add(connTimeout))

	log.Printf("New connection from %s", s.conn.RemoteAddr())

	// Send greeting
	s.writeResponse("* OK IMAP4rev1 Journal Server Ready")

	for s.state != stateLogout {
		// Reset deadline on each command
		s.conn.SetDeadline(time.Now().Add(connTimeout))

		line, err := s.readLine()
		if err != nil {
			if err != io.EOF {
				log.Printf("Read error from %s: %v", s.conn.RemoteAddr(), err)
			}
			return
		}

		s.handleCommand(line)
	}

	log.Printf("Connection closed from %s", s.conn.RemoteAddr())
}

func (s *Session) readLine() (string, error) {
	var line []byte
	for {
		part, isPrefix, err := s.reader.ReadLine()
		if err != nil {
			return "", err
		}
		line = append(line, part...)
		if !isPrefix {
			break
		}
		if len(line) > maxLineLength {
			return "", fmt.Errorf("line too long")
		}
	}
	return string(line), nil
}

func (s *Session) writeResponse(format string, args ...interface{}) {
	msg := fmt.Sprintf(format, args...)
	s.conn.Write([]byte(msg + "\r\n"))
}

func (s *Session) handleCommand(line string) {
	// Parse: TAG COMMAND [args...]
	parts := strings.SplitN(strings.TrimSpace(line), " ", 3)
	if len(parts) < 2 {
		s.writeResponse("* BAD Invalid command")
		return
	}

	tag := parts[0]
	command := strings.ToUpper(parts[1])
	var args string
	if len(parts) > 2 {
		args = parts[2]
	}

	s.tag = tag

	switch command {
	case "CAPABILITY":
		s.handleCapability()
	case "NOOP":
		s.handleNoop()
	case "LOGOUT":
		s.handleLogout()
	case "LOGIN":
		s.handleLogin(args)
	case "AUTHENTICATE":
		s.handleAuthenticate(args)
	case "LIST":
		s.handleList(args)
	case "LSUB":
		s.handleLsub(args)
	case "SELECT":
		s.handleSelect(args)
	case "EXAMINE":
		s.handleExamine(args)
	case "CREATE":
		s.handleCreate(args)
	case "DELETE":
		s.handleDelete(args)
	case "RENAME":
		s.handleRename(args)
	case "SUBSCRIBE":
		s.handleSubscribe(args)
	case "UNSUBSCRIBE":
		s.handleUnsubscribe(args)
	case "STATUS":
		s.handleStatus(args)
	case "APPEND":
		s.handleAppend(args)
	case "CHECK":
		s.handleCheck()
	case "CLOSE":
		s.handleClose()
	case "EXPUNGE":
		s.handleExpunge()
	case "SEARCH":
		s.handleSearch(args)
	case "FETCH":
		s.handleFetch(args)
	case "STORE":
		s.handleStore(args)
	case "COPY":
		s.handleCopy(args)
	case "UID":
		s.handleUID(args)
	case "NAMESPACE":
		s.handleNamespace()
	case "ID":
		s.handleID(args)
	case "ENABLE":
		s.handleEnable(args)
	case "IDLE":
		s.handleIdle()
	case "STARTTLS":
		s.writeResponse("%s BAD STARTTLS not supported on this connection", tag)
	default:
		s.writeResponse("%s BAD Unknown command %s", tag, command)
	}
}

// --- Command Handlers ---

func (s *Session) handleCapability() {
	s.writeResponse("* CAPABILITY IMAP4rev1 AUTH=PLAIN AUTH=LOGIN LITERAL+ IDLE NAMESPACE ID APPENDLIMIT=%d", maxAppendSize)
	s.writeResponse("%s OK CAPABILITY completed", s.tag)
}

func (s *Session) handleNoop() {
	s.writeResponse("%s OK NOOP completed", s.tag)
}

func (s *Session) handleLogout() {
	s.writeResponse("* BYE IMAP4rev1 Server logging out")
	s.writeResponse("%s OK LOGOUT completed", s.tag)
	s.state = stateLogout
}

func (s *Session) handleLogin(args string) {
	// Accept any credentials
	if args == "" {
		s.writeResponse("%s BAD LOGIN requires userid and password", s.tag)
		return
	}
	s.state = stateAuthenticated
	log.Printf("Login from %s (accepted)", s.conn.RemoteAddr())
	s.writeResponse("%s OK LOGIN completed", s.tag)
}

func (s *Session) handleAuthenticate(args string) {
	mechanism := strings.ToUpper(strings.TrimSpace(args))

	switch mechanism {
	case "PLAIN":
		// Send continuation
		s.writeResponse("+")
		// Read the base64 encoded credentials (we don't care about them)
		_, err := s.readLine()
		if err != nil {
			return
		}
		s.state = stateAuthenticated
		log.Printf("AUTHENTICATE PLAIN from %s (accepted)", s.conn.RemoteAddr())
		s.writeResponse("%s OK AUTHENTICATE completed", s.tag)
	case "LOGIN":
		// Send continuation for username
		s.writeResponse("+ VXNlcm5hbWU6") // "Username:" in base64
		_, err := s.readLine()
		if err != nil {
			return
		}
		// Send continuation for password
		s.writeResponse("+ UGFzc3dvcmQ6") // "Password:" in base64
		_, err = s.readLine()
		if err != nil {
			return
		}
		s.state = stateAuthenticated
		log.Printf("AUTHENTICATE LOGIN from %s (accepted)", s.conn.RemoteAddr())
		s.writeResponse("%s OK AUTHENTICATE completed", s.tag)
	default:
		s.writeResponse("%s NO Unsupported authentication mechanism", s.tag)
	}
}

func (s *Session) handleNamespace() {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}
	// Personal namespace, other users, shared
	s.writeResponse("* NAMESPACE ((\"\" \"/\")) NIL NIL")
	s.writeResponse("%s OK NAMESPACE completed", s.tag)
}

func (s *Session) handleID(args string) {
	s.writeResponse("* ID (\"name\" \"imap-journal\" \"version\" \"1.0\")")
	s.writeResponse("%s OK ID completed", s.tag)
}

func (s *Session) handleEnable(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}
	s.writeResponse("* ENABLED")
	s.writeResponse("%s OK ENABLE completed", s.tag)
}

func (s *Session) handleList(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}

	ref, pattern := parseListArgs(args)
	_ = ref

	if pattern == "" {
		// Return hierarchy delimiter
		s.writeResponse("* LIST (\\Noselect) \"/\" \"\"")
		s.writeResponse("%s OK LIST completed", s.tag)
		return
	}

	// Match mailboxes against pattern
	if matchesPattern(pattern, "INBOX") {
		s.writeResponse("* LIST (\\HasNoChildren) \"/\" INBOX")
	}
	if matchesPattern(pattern, "Drafts") {
		s.writeResponse("* LIST (\\HasNoChildren \\Drafts) \"/\" Drafts")
	}
	if matchesPattern(pattern, "Sent") {
		s.writeResponse("* LIST (\\HasNoChildren \\Sent) \"/\" Sent")
	}
	if matchesPattern(pattern, "Trash") {
		s.writeResponse("* LIST (\\HasNoChildren \\Trash) \"/\" Trash")
	}

	s.writeResponse("%s OK LIST completed", s.tag)
}

func (s *Session) handleLsub(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}

	_, pattern := parseListArgs(args)

	if pattern == "" || pattern == "*" || pattern == "%" {
		s.writeResponse("* LSUB () \"/\" INBOX")
		s.writeResponse("* LSUB () \"/\" Drafts")
		s.writeResponse("* LSUB () \"/\" Sent")
		s.writeResponse("* LSUB () \"/\" Trash")
	}

	s.writeResponse("%s OK LSUB completed", s.tag)
}

func (s *Session) handleSelect(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}

	mailbox := parseMailboxName(args)
	if !knownMailboxes[mailbox] {
		s.writeResponse("%s NO Mailbox does not exist", s.tag)
		return
	}

	s.selected = mailbox
	s.state = stateSelected

	// All mailboxes are always empty
	s.writeResponse("* 0 EXISTS")
	s.writeResponse("* 0 RECENT")
	s.writeResponse("* OK [UIDVALIDITY 1] UIDs valid")
	s.writeResponse("* OK [UIDNEXT 1] Predicted next UID")
	s.writeResponse("* OK [HIGHESTMODSEQ 1] Highest")
	s.writeResponse("* FLAGS (\\Seen \\Answered \\Flagged \\Deleted \\Draft)")
	s.writeResponse("* OK [PERMANENTFLAGS (\\Seen \\Answered \\Flagged \\Deleted \\Draft \\*)] Flags permitted")
	s.writeResponse("%s OK [READ-WRITE] SELECT completed", s.tag)
}

func (s *Session) handleExamine(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}

	mailbox := parseMailboxName(args)
	if !knownMailboxes[mailbox] {
		s.writeResponse("%s NO Mailbox does not exist", s.tag)
		return
	}

	s.selected = mailbox
	s.state = stateSelected

	s.writeResponse("* 0 EXISTS")
	s.writeResponse("* 0 RECENT")
	s.writeResponse("* OK [UIDVALIDITY 1] UIDs valid")
	s.writeResponse("* OK [UIDNEXT 1] Predicted next UID")
	s.writeResponse("* FLAGS (\\Seen \\Answered \\Flagged \\Deleted \\Draft)")
	s.writeResponse("* OK [PERMANENTFLAGS ()] No permanent flags")
	s.writeResponse("%s OK [READ-ONLY] EXAMINE completed", s.tag)
}

func (s *Session) handleCreate(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}
	// Pretend success
	s.writeResponse("%s OK CREATE completed", s.tag)
}

func (s *Session) handleDelete(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}
	s.writeResponse("%s OK DELETE completed", s.tag)
}

func (s *Session) handleRename(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}
	s.writeResponse("%s OK RENAME completed", s.tag)
}

func (s *Session) handleSubscribe(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}
	s.writeResponse("%s OK SUBSCRIBE completed", s.tag)
}

func (s *Session) handleUnsubscribe(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}
	s.writeResponse("%s OK UNSUBSCRIBE completed", s.tag)
}

func (s *Session) handleStatus(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}

	mailbox, items := parseStatusArgs(args)
	if !knownMailboxes[mailbox] {
		s.writeResponse("%s NO Mailbox does not exist", s.tag)
		return
	}

	// All zeros since we have no messages
	var results []string
	for _, item := range items {
		switch strings.ToUpper(item) {
		case "MESSAGES":
			results = append(results, "MESSAGES 0")
		case "RECENT":
			results = append(results, "RECENT 0")
		case "UIDNEXT":
			results = append(results, "UIDNEXT 1")
		case "UIDVALIDITY":
			results = append(results, "UIDVALIDITY 1")
		case "UNSEEN":
			results = append(results, "UNSEEN 0")
		case "HIGHESTMODSEQ":
			results = append(results, "HIGHESTMODSEQ 1")
		}
	}

	s.writeResponse("* STATUS %s (%s)", mailbox, strings.Join(results, " "))
	s.writeResponse("%s OK STATUS completed", s.tag)
}

func (s *Session) handleAppend(args string) {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}

	mailbox, size, err := parseAppendArgs(args)
	if err != nil {
		s.writeResponse("%s BAD %v", s.tag, err)
		return
	}

	if size > maxAppendSize {
		s.writeResponse("%s NO Message too large", s.tag)
		// Still need to consume the data if client sends it
		return
	}

	if size <= 0 {
		s.writeResponse("%s BAD Invalid message size", s.tag)
		return
	}

	// Send continuation if this is a literal (non-literal+ case)
	// The + was already sent or the literal+ means we don't need to
	// We need to detect if continuation is needed
	if !strings.Contains(args, "+}") {
		s.writeResponse("+ Ready for literal data")
	}

	// Read exactly `size` bytes
	data := make([]byte, size)
	n, err := io.ReadFull(s.reader, data)
	if err != nil {
		log.Printf("Error reading APPEND data: %v (read %d of %d)", err, n, size)
		s.writeResponse("%s BAD Failed to read message data", s.tag)
		return
	}

	// Read the trailing CRLF after the literal
	s.readLine()

	// Process only if target is Drafts
	normalizedMailbox := normalizeMailboxName(mailbox)
	if normalizedMailbox == "Drafts" {
		subject, body := ParseMessage(data)
		if subject != "" || body != "" {
			now := time.Now()
			if err := s.journal.Append(now, subject, body); err != nil {
				log.Printf("Error writing to journal: %v", err)
				s.writeResponse("%s NO Internal error", s.tag)
				return
			}
			log.Printf("Journal entry added: %s", subject)
		}
	}

	s.writeResponse("%s OK APPEND completed", s.tag)
}

func (s *Session) handleCheck() {
	if s.state < stateSelected {
		s.writeResponse("%s BAD Not in selected state", s.tag)
		return
	}
	s.writeResponse("%s OK CHECK completed", s.tag)
}

func (s *Session) handleClose() {
	if s.state < stateSelected {
		s.writeResponse("%s BAD Not in selected state", s.tag)
		return
	}
	s.state = stateAuthenticated
	s.selected = ""
	s.writeResponse("%s OK CLOSE completed", s.tag)
}

func (s *Session) handleExpunge() {
	if s.state < stateSelected {
		s.writeResponse("%s BAD Not in selected state", s.tag)
		return
	}
	// Nothing to expunge - always empty
	s.writeResponse("%s OK EXPUNGE completed", s.tag)
}

func (s *Session) handleSearch(args string) {
	if s.state < stateSelected {
		s.writeResponse("%s BAD Not in selected state", s.tag)
		return
	}
	// No messages, empty result
	s.writeResponse("* SEARCH")
	s.writeResponse("%s OK SEARCH completed", s.tag)
}

func (s *Session) handleFetch(args string) {
	if s.state < stateSelected {
		s.writeResponse("%s BAD Not in selected state", s.tag)
		return
	}
	// No messages to fetch
	s.writeResponse("%s OK FETCH completed", s.tag)
}

func (s *Session) handleStore(args string) {
	if s.state < stateSelected {
		s.writeResponse("%s BAD Not in selected state", s.tag)
		return
	}
	s.writeResponse("%s OK STORE completed", s.tag)
}

func (s *Session) handleCopy(args string) {
	if s.state < stateSelected {
		s.writeResponse("%s BAD Not in selected state", s.tag)
		return
	}
	s.writeResponse("%s NO No messages to copy", s.tag)
}

func (s *Session) handleUID(args string) {
	if s.state < stateSelected {
		s.writeResponse("%s BAD Not in selected state", s.tag)
		return
	}

	parts := strings.SplitN(args, " ", 2)
	if len(parts) < 1 {
		s.writeResponse("%s BAD UID requires a command", s.tag)
		return
	}

	subCmd := strings.ToUpper(parts[0])
	var subArgs string
	if len(parts) > 1 {
		subArgs = parts[1]
	}

	switch subCmd {
	case "SEARCH":
		s.writeResponse("* SEARCH")
		s.writeResponse("%s OK UID SEARCH completed", s.tag)
	case "FETCH":
		// No messages
		s.writeResponse("%s OK UID FETCH completed", s.tag)
	case "STORE":
		s.writeResponse("%s OK UID STORE completed", s.tag)
	case "COPY":
		s.writeResponse("%s NO No messages to copy", s.tag)
	case "MOVE":
		s.writeResponse("%s NO No messages to move", s.tag)
	case "EXPUNGE":
		s.writeResponse("%s OK UID EXPUNGE completed", s.tag)
	default:
		_ = subArgs
		s.writeResponse("%s BAD Unknown UID command", s.tag)
	}
}

func (s *Session) handleIdle() {
	if s.state < stateAuthenticated {
		s.writeResponse("%s BAD Not authenticated", s.tag)
		return
	}
	s.writeResponse("+ idling")
	// Wait for DONE
	for {
		s.conn.SetDeadline(time.Now().Add(30 * time.Minute))
		line, err := s.readLine()
		if err != nil {
			return
		}
		if strings.ToUpper(strings.TrimSpace(line)) == "DONE" {
			break
		}
	}
	s.writeResponse("%s OK IDLE terminated", s.tag)
}
