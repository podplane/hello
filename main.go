// Podplane <https://podplane.dev>
// Copyright 2026 Nadrama Pty Ltd
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"bytes"
	"embed"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"strings"
	"unicode/utf8"
)

const maxMessageFileSize = 200 * 1024

//go:embed index.html index.css logo.svg favicon.svg favicon.ico
var content embed.FS

// overlayFS reads from override first and falls back to fallback for missing files.
type overlayFS struct {
	override fs.FS
	fallback fs.FS
}

// Open opens name from the override or, when absent, from the fallback.
func (f overlayFS) Open(name string) (fs.File, error) {
	file, err := f.override.Open(name)
	if err == nil || !os.IsNotExist(err) {
		return file, err
	}
	return f.fallback.Open(name)
}

func main() {
	addr := ":" + getEnv("PORT", "8080")
	certFile := os.Getenv("TLS_CERT_FILE")
	keyFile := os.Getenv("TLS_KEY_FILE")
	if (certFile == "") != (keyFile == "") {
		log.Fatal("TLS_CERT_FILE and TLS_KEY_FILE must either both be set or both be unset")
	}

	var site fs.FS = content
	if dir := os.Getenv("TEMPLATES_DIR"); dir != "" {
		info, err := os.Stat(dir)
		if err != nil {
			log.Fatal(err)
		}
		if !info.IsDir() {
			log.Fatalf("TEMPLATES_DIR %q is not a directory", dir)
		}
		site = overlayFS{override: os.DirFS(dir), fallback: content}
	}

	message := helloMessage()
	indexHTML, err := renderIndex(site, message)
	if err != nil {
		log.Fatal(err)
	}

	files := http.FileServer(http.FS(site))
	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" && r.URL.Path != "/index.html" {
			files.ServeHTTP(w, r)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if _, err := w.Write(indexHTML); err != nil {
			log.Printf("write index: %v", err)
		}
	})

	log.Printf("serving hello page on %s", addr)
	if certFile != "" {
		err = http.ListenAndServeTLS(addr, certFile, keyFile, mux)
	} else {
		err = http.ListenAndServe(addr, mux)
	}
	if err != nil {
		log.Fatal(err)
	}
}

// renderIndex renders the site's index page with message as the page heading.
func renderIndex(site fs.FS, message string) ([]byte, error) {
	index, err := template.ParseFS(site, "index.html")
	if err != nil {
		return nil, err
	}
	var page bytes.Buffer
	err = index.Execute(&page, struct {
		Message string
	}{
		Message: message,
	})
	return page.Bytes(), err
}

// getEnv returns the environment variable for key, or fallback when it is unset.
func getEnv(key, fallback string) string {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	return value
}

// helloMessage returns HELLO_MESSAGE, or the default message when it is unset.
// When HELLO_MESSAGE starts with '/', it is treated as a file path and the
// rendered message is either the file contents or a safe-to-display error.
func helloMessage() string {
	message := getEnv("HELLO_MESSAGE", "Hello, World!")
	if !strings.HasPrefix(message, "/") {
		return message
	}

	file, err := os.Open(message)
	if err != nil {
		return err.Error()
	}
	defer func() {
		if err := file.Close(); err != nil {
			log.Printf("close %s: %v", message, err)
		}
	}()

	contents, err := io.ReadAll(io.LimitReader(file, maxMessageFileSize+1))
	if err != nil {
		return "read " + message + ": " + err.Error()
	}
	if len(contents) > maxMessageFileSize {
		return "read " + message + ": file is larger than 200 KiB"
	}
	if !utf8.Valid(contents) || strings.ContainsFunc(string(contents), func(r rune) bool {
		return r < ' ' && r != '\t' && r != '\n' && r != '\r'
	}) {
		return "read " + message + ": file contains binary or non-UTF-8 data"
	}
	return string(contents)
}
