package main

import (
	"io"
	"log"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"
)

const maxFile = 5 << 20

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
	if utf8.RuneCountInString(body) > 4000 || header.Size < 1 || header.Size > maxFile || len(header.Filename) > 255 {
		return nil, invalid("Use a non-empty file up to 5 MB, a short filename and a caption up to 4000 characters.")
	}
	data, err := io.ReadAll(file)
	if err != nil {
		return nil, err
	}
	contentType := http.DetectContentType(data)
	switch contentType {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
	default:
		contentType = "application/octet-stream"
	}
	var id int
	err = q.db.QueryRow(q, `WITH sent AS (
		INSERT INTO messages(channel_id,user_id,body)
		SELECT channel_id,user_id,$1 FROM access WHERE user_id=$2 AND channel_id=$3 RETURNING id
	) INSERT INTO attachments SELECT id,$4,$5,$6 FROM sent RETURNING message_id`,
		body, q.user, q.id(), header.Filename, contentType, data).Scan(&id)
	if err != nil {
		return nil, err
	}
	q.notifyChannel(q.id(), q.user)
	return id, nil
}

func (q *request) download() (any, error) {
	var name, contentType string
	var data []byte
	err := q.db.QueryRow(q, `SELECT f.filename,f.mime,f.content FROM attachments f
		JOIN messages m ON m.id=f.message_id JOIN access a ON m.channel_id=a.channel_id
		WHERE m.id=$1 AND a.user_id=$2`, q.id(), q.user).Scan(&name, &contentType, &data)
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
