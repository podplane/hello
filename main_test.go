// Podplane <https://podplane.dev>
// Copyright 2026 Nadrama Pty Ltd
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRenderIndexUsesConfiguredMessage verifies message rendering and escaping.
func TestRenderIndexUsesConfiguredMessage(t *testing.T) {
	body, err := renderIndex(content, templateData{
		Message:   `Hello <@TestRenderIndexUsesConfiguredMessage>!`,
		BrandName: "Podplane",
		BrandURL:  "https://podplane.dev",
		BrandHost: "podplane.dev",
		BrandLogo: "logo.svg",
	})
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(body), "TestRenderIndexUsesConfiguredMessage") {
		t.Fatalf("body does not contain custom message:\n%s", body)
	}

	if !strings.Contains(string(body), "Hello &lt;@TestRenderIndexUsesConfiguredMessage&gt;!") {
		t.Fatalf("body does not contain escaped message:\n%s", body)
	}
}

// TestHelloMessageReadsAbsoluteFilePath verifies file-backed messages.
func TestHelloMessageReadsAbsoluteFilePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "message.txt")
	if err := os.WriteFile(path, []byte("Secret <message>\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HELLO_MESSAGE", path)

	message := helloMessage()
	if message != "Secret <message>\n" {
		t.Fatalf("message = %q, want file contents", message)
	}

	body, err := renderIndex(content, templateData{Message: message})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "Secret &lt;message&gt;") {
		t.Fatalf("body does not contain escaped file message:\n%s", body)
	}
}

// TestOverlayFSOverridesTemplateFilesAndFallsBack verifies partial overrides.
func TestOverlayFSOverridesTemplateFilesAndFallsBack(t *testing.T) {
	dir := t.TempDir()
	customIndex := []byte(`<title>Podmin</title><h1>{{ .Message }}</h1>`)
	if err := os.WriteFile(filepath.Join(dir, "index.html"), customIndex, 0o600); err != nil {
		t.Fatal(err)
	}

	site := overlayFS{override: os.DirFS(dir), fallback: content}
	body, err := renderIndex(site, templateData{Message: "Hello from Podmin"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), "Podmin") || !strings.Contains(string(body), "Hello from Podmin") {
		t.Fatalf("body does not contain custom template and message:\n%s", body)
	}

	got, err := fs.ReadFile(site, "index.css")
	if err != nil {
		t.Fatal(err)
	}
	want, err := content.ReadFile("index.css")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatal("missing template file did not fall back to embedded content")
	}
}

// TestRenderIndexCanReplaceLogoWithBrandName verifies the text logo fallback.
func TestRenderIndexCanReplaceLogoWithBrandName(t *testing.T) {
	body, err := renderIndex(content, templateData{
		Message:   "Hello",
		BrandName: "Podmin",
		BrandURL:  "https://podmin.dev",
		BrandHost: "podmin.dev",
	})
	if err != nil {
		t.Fatal(err)
	}
	page := string(body)
	if !strings.Contains(page, `<h1 class="brand-name">Podmin</h1>`) {
		t.Fatalf("body does not contain brand heading:\n%s", body)
	}
	if strings.Contains(page, `<img`) {
		t.Fatalf("body contains hidden logo:\n%s", body)
	}
	if !strings.Contains(page, `<h2 class="message">Hello`) {
		t.Fatalf("body does not contain h2 message:\n%s", body)
	}
	if !strings.Contains(page, `href="https://podmin.dev"`) || !strings.Contains(page, `>podmin.dev</a>`) {
		t.Fatalf("body does not contain brand URL:\n%s", body)
	}
}

// TestRenderIndexUsesRemoteBrandLogo verifies remote image URLs.
func TestRenderIndexUsesRemoteBrandLogo(t *testing.T) {
	body, err := renderIndex(content, templateData{
		BrandName: "Podmin",
		BrandURL:  "https://podmin.dev",
		BrandHost: "podmin.dev",
		BrandLogo: "https://podmin.dev/logo.svg",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(body), `src="https://podmin.dev/logo.svg"`) {
		t.Fatalf("body does not contain remote logo:\n%s", body)
	}
}

// TestHelloMessageReturnsReadErrorForMissingFile verifies missing file errors.
func TestHelloMessageReturnsReadErrorForMissingFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.txt")
	t.Setenv("HELLO_MESSAGE", path)

	message := helloMessage()
	if !strings.Contains(message, path) || !strings.Contains(message, "no such file") {
		t.Fatalf("message = %q, want missing file error", message)
	}
}

// TestHelloMessageRejectsOversizedFiles verifies the message size limit.
func TestHelloMessageRejectsOversizedFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "message.txt")
	contents := strings.Repeat("a", maxMessageFileSize+1)
	if err := os.WriteFile(path, []byte(contents), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HELLO_MESSAGE", path)

	message := helloMessage()
	if !strings.Contains(message, path) || !strings.Contains(message, "larger than 200 KiB") {
		t.Fatalf("message = %q, want size limit error", message)
	}
}

// TestHelloMessageRejectsBinaryData verifies that messages must be UTF-8 text.
func TestHelloMessageRejectsBinaryData(t *testing.T) {
	path := filepath.Join(t.TempDir(), "message.txt")
	if err := os.WriteFile(path, []byte{'h', 'i', 0x00}, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HELLO_MESSAGE", path)

	message := helloMessage()
	if !strings.Contains(message, path) || !strings.Contains(message, "binary or non-UTF-8 data") {
		t.Fatalf("message = %q, want binary data error", message)
	}
}
