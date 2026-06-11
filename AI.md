

# Go IMAP Server for Journal Capture

Here's a complete IMAP server that accepts any credentials, serves empty mailboxes, and captures drafts saved to the "Drafts" folder, appending them to `journal.org` in Org-mode format.

## Project Structure

```
imap-journal/
├── go.mod
├── go.sum
├── main.go
├── server.go
├── session.go
├── parser.go
├── journal.go
└── mime.go
```

## Build and Run

```bash
cd imap-journal
go mod tidy
go build -o imap-journal .

# Run plain (no TLS) on port 143
./imap-journal -addr :143

# Run with TLS on port 993
./imap-journal -addr :993 -cert server.crt -key server.key

# Run both
./imap-journal -addr :993 -cert server.crt -key server.key -plain :143

# Custom journal path
./imap-journal -addr :143 -journal /path/to/journal.org
```

## Generate a self-signed cert (for testing)

```bash
openssl req -x509 -newkey rsa:4096 -keyout server.key -out server.crt \
  -days 3650 -nodes -subj '/CN=localhost'
```

## How it Works

| Aspect | Behavior |
|---|---|
| **Authentication** | Accepts ANY username/password via LOGIN or AUTHENTICATE PLAIN/LOGIN |
| **Mailboxes** | Presents INBOX, Drafts, Sent, Trash — all permanently empty |
| **FETCH/SEARCH** | Always returns empty results — no messages ever served |
| **APPEND to Drafts** | Parses the MIME message, extracts Subject + plain text body, appends to `journal.org` |
| **APPEND to others** | Silently accepts and discards |
| **Rate limiting** | Max 100 concurrent connections, 10 connections/minute per IP |
| **Timeouts** | 5-minute idle timeout per connection |
| **Max message size** | 10MB |

## Example Output in `journal.org`

When your mail client saves a draft with:
- Subject: `我写了一个程序`  
- Body: `程序的内容是`

The file gets:

```org
**** [2025-06-11 Wed 09:11] 我写了一个程序
程序的内容是
```

## Security Notes

1. **No messages served** — an attacker connecting sees only empty mailboxes, there's nothing to steal
2. **Rate limiting** — prevents connection flooding
3. **Connection limits** — caps total and per-IP connections
4. **Timeouts** — idle connections are dropped after 5 minutes
5. **Size limits** — rejects oversized APPEND payloads
6. **No credentials stored** — accepts everything, stores nothing about authentication
7. **Append-only journal** — the server can only append to one file, no read/delete/exec capability
8. **Use TLS in production** — provide cert/key to encrypt traffic, especially since it's internet-facing
