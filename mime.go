package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/textproto"
	"strings"
)

// ParseMessage extracts subject and plain-text body from a raw email message
func ParseMessage(data []byte) (subject, body string) {
	// Split headers and body
	headerEnd := bytes.Index(data, []byte("\r\n\r\n"))
	if headerEnd < 0 {
		headerEnd = bytes.Index(data, []byte("\n\n"))
	}
	if headerEnd < 0 {
		subject = extractSubjectFromHeaders(data)
		return subject, ""
	}

	headerData := data[:headerEnd]
	bodyData := data[headerEnd:]
	// Strip the delimiter
	if bytes.HasPrefix(bodyData, []byte("\r\n\r\n")) {
		bodyData = bodyData[4:]
	} else if bytes.HasPrefix(bodyData, []byte("\n\n")) {
		bodyData = bodyData[2:]
	}

	headers := parseHeaders(headerData)
	subject = decodeHeader(headers.Get("Subject"))

	contentType := headers.Get("Content-Type")
	if contentType == "" {
		contentType = "text/plain"
	}

	transferEncoding := strings.ToLower(headers.Get("Content-Transfer-Encoding"))
	body = extractBody(bodyData, contentType, transferEncoding)

	return subject, body
}

func extractSubjectFromHeaders(data []byte) string {
	headers := parseHeaders(data)
	return decodeHeader(headers.Get("Subject"))
}

func parseHeaders(data []byte) textproto.MIMEHeader {
	// Normalize to \r\n and add terminator
	normalized := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	normalized = bytes.ReplaceAll(normalized, []byte("\n"), []byte("\r\n"))
	if !bytes.HasSuffix(normalized, []byte("\r\n\r\n")) {
		normalized = append(normalized, []byte("\r\n\r\n")...)
	}

	reader := textproto.NewReader(bufio.NewReader(bytes.NewReader(normalized)))
	headers, err := reader.ReadMIMEHeader()
	if err != nil && headers == nil {
		return textproto.MIMEHeader{}
	}
	return headers
}

func extractBody(data []byte, contentType, transferEncoding string) string {
	mediaType, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return decodeTransferEncoding(data, transferEncoding)
	}

	if strings.HasPrefix(mediaType, "multipart/") {
		boundary := params["boundary"]
		if boundary == "" {
			return ""
		}
		return extractMultipartBody(data, boundary)
	}

	decoded := decodeTransferEncoding(data, transferEncoding)

	if strings.HasPrefix(mediaType, "text/plain") {
		charset := strings.ToLower(params["charset"])
		return decodeCharset(decoded, charset)
	}

	if strings.HasPrefix(mediaType, "text/html") {
		charset := strings.ToLower(params["charset"])
		text := decodeCharset(decoded, charset)
		return stripHTML(text)
	}

	return decoded
}

func extractMultipartBody(data []byte, boundary string) string {
	reader := multipart.NewReader(bytes.NewReader(data), boundary)

	var plainText string
	var htmlText string

	for {
		part, err := reader.NextPart()
		if err != nil {
			break
		}

		partContentType := part.Header.Get("Content-Type")
		partEncoding := strings.ToLower(part.Header.Get("Content-Transfer-Encoding"))

		partData, err := io.ReadAll(io.LimitReader(part, maxAppendSize))
		if err != nil {
			continue
		}

		mediaType, params, err := mime.ParseMediaType(partContentType)
		if err != nil {
			continue
		}

		decoded := decodeTransferEncoding(partData, partEncoding)

		if strings.HasPrefix(mediaType, "multipart/") {
			subBoundary := params["boundary"]
			if subBoundary != "" {
				result := extractMultipartBody(partData, subBoundary)
				if result != "" {
					return result
				}
			}
			continue
		}

		charset := strings.ToLower(params["charset"])

		if strings.HasPrefix(mediaType, "text/plain") {
			plainText = decodeCharset(decoded, charset)
		} else if strings.HasPrefix(mediaType, "text/html") && plainText == "" {
			htmlText = stripHTML(decodeCharset(decoded, charset))
		}
	}

	if plainText != "" {
		return plainText
	}
	return htmlText
}

func decodeTransferEncoding(data []byte, encoding string) string {
	switch strings.TrimSpace(encoding) {
	case "base64":
		// Remove whitespace
		cleaned := strings.Map(func(r rune) rune {
			if r == '\r' || r == '\n' || r == ' ' || r == '\t' {
				return -1
			}
			return r
		}, string(data))
		// Fix padding
		for len(cleaned)%4 != 0 {
			cleaned += "="
		}
		decoded, err := base64.StdEncoding.DecodeString(cleaned)
		if err != nil {
			return string(data)
		}
		return string(decoded)
	case "quoted-printable":
		reader := quotedprintable.NewReader(bytes.NewReader(data))
		decoded, err := io.ReadAll(reader)
		if err != nil {
			return string(data)
		}
		return string(decoded)
	default:
		return string(data)
	}
}

func decodeCharset(s string, charset string) string {
	switch charset {
	case "", "utf-8", "us-ascii", "ascii", "utf8":
		return s
	default:
		// Best effort: return as-is. Add golang.org/x/text for full charset support.
		return s
	}
}

func decodeHeader(s string) string {
	dec := &mime.WordDecoder{}
	decoded, err := dec.DecodeHeader(s)
	if err != nil {
		return s
	}
	return decoded
}

func stripHTML(s string) string {
	var result strings.Builder
	inTag := false
	inEntity := false
	var entity strings.Builder

	for _, r := range s {
		if inEntity {
			entity.WriteRune(r)
			if r == ';' {
				entityStr := entity.String()
				switch entityStr {
				case "&amp;":
					result.WriteRune('&')
				case "&lt;":
					result.WriteRune('<')
				case "&gt;":
					result.WriteRune('>')
				case "&quot;":
					result.WriteRune('"')
				case "&nbsp;":
					result.WriteRune(' ')
				case "&#39;":
					result.WriteRune('\'')
				default:
					result.WriteString(entityStr)
				}
				inEntity = false
				entity.Reset()
			}
			continue
		}
		if r == '<' {
			inTag = true
			continue
		}
		if r == '>' && inTag {
			inTag = false
			continue
		}
		if r == '&' && !inTag {
			inEntity = true
			entity.WriteRune(r)
			continue
		}
		if !inTag {
			result.WriteRune(r)
		}
	}
	return strings.TrimSpace(result.String())
}
