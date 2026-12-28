package main

import (
	"io"
	"log"
	"mime"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

const maxFile = 5 << 20

type attachment struct {
	name, mime string
	data       []byte
}

func (q *request) upload() (any, error) {
	q.r.Body = http.MaxBytesReader(q.w, q.r.Body, maxFile+(64<<10))
	if err := q.r.ParseMultipartForm(maxFile); err != nil {
		return nil, invalid("Upload one file up to 5 MB.")
	}
	file, header, err := q.r.FormFile("file")
	if err != nil {
		return nil, invalid("Select a file.")
	}
	defer file.Close()
	body := strings.TrimSpace(q.r.PostFormValue("body"))
	if strings.HasPrefix(body, "/") {
		return nil, invalid("Commands cannot be sent as captions.")
	}
	if utf8.RuneCountInString(body) > 4000 || header.Size < 1 || header.Size > maxFile || len(header.Filename) > 255 {
		return nil, invalid("Use a non-empty file up to 5 MB, a short filename and a caption up to 4000 characters.")
	}
	var replyTo int64
	if raw := q.r.PostFormValue("replyTo"); raw != "" {
		if replyTo, err = strconv.ParseInt(raw, 10, 64); err != nil || replyTo < 1 {
			return nil, invalid("Choose a message to reply to.")
		}
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	contentType := http.DetectContentType(data)
	if contentType == "image/gif" {
		if !q.flags["gifs"] {
			return nil, invalid("GIF uploads are turned off.")
		}
	} else if !q.flags["uploads"] {
		return nil, invalid("File uploads are turned off.")
	}
	switch contentType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		contentType = "application/octet-stream"
	}
	return q.post(q.id(), body, &attachment{name: header.Filename, mime: contentType, data: data}, replyTo)
}

func (q *request) download() (any, error) {
	var name, contentType string
	var data []byte
	err := q.db.QueryRowContext(q, `SELECT f.filename,f.mime,f.content FROM attachments f
		JOIN messages m ON m.id=f.message_id JOIN access a ON m.channel_id=a.channel_id
		WHERE m.id=?1 AND a.user_id=?2 AND (m.queued_until IS NULL OR m.queued_until>datetime('now','subsec'))`, q.id(), q.user).Scan(&name, &contentType, &data)
	if err != nil {
		return nil, err
	}
	disposition := "attachment"
	if strings.HasPrefix(contentType, "image/") {
		disposition = "inline"
	}
	q.w.Header().Set("Content-Type", contentType)
	q.w.Header().Set("Content-Disposition", mime.FormatMediaType(disposition, map[string]string{"filename": name}))
	q.w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	if _, err := q.w.Write(data); err != nil {
		log.Print(err)
	}
	return nil, nil
}
