package service

import (
	"encoding/base64"
	"strings"
	"testing"
)

func TestLocalStorage_SaveDataURI_Whitelist(t *testing.T) {
	st := NewLocalStorage(t.TempDir())

	validPNG := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte{
		0x89, 0x50, 0x4E, 0x47, 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D, 0x49, 0x48, 0x44, 0x52,
		0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, 0x01, 0x08, 0x06, 0x00, 0x00, 0x00, 0x1F, 0x15, 0xC4,
		0x89, 0x00, 0x00, 0x00, 0x0A, 0x49, 0x44, 0x41, 0x54, 0x78, 0x9C, 0x63, 0x00, 0x01, 0x00, 0x00,
		0x05, 0x00, 0x01, 0x0D, 0x0A, 0x2D, 0xB4, 0x00, 0x00, 0x00, 0x00, 0x49, 0x45, 0x4E, 0x44, 0xAE,
		0x42, 0x60, 0x82,
	})
	validPDF := "data:application/pdf;base64," + base64.StdEncoding.EncodeToString([]byte("%PDF-1.4\n1 0 obj\n<<>>\nendobj\n%%EOF"))
	txtFile := "data:text/plain;base64," + base64.StdEncoding.EncodeToString([]byte("hello world"))
	htmlFile := "data:text/html;base64," + base64.StdEncoding.EncodeToString([]byte("<html><script>alert(1)</script></html>"))
	svgFile := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte("<svg xmlns=\"http://www.w3.org/2000/svg\" onload=\"alert(1)\"></svg>"))

	// 1. Valid PNG allowed in template_piagam
	rel, err := st.SaveDataURI("template_piagam", "Piagam_Test", "blangko.png", validPNG)
	if err != nil {
		t.Fatalf("expected valid PNG to succeed, got: %v", err)
	}
	if !strings.HasSuffix(rel, ".png") {
		t.Fatalf("expected .png extension, got: %s", rel)
	}

	// 2. PNG bytes disguised with .html filename must be forced to .png
	rel2, err := st.SaveDataURI("template_piagam", "Piagam_Test", "evil.html", validPNG)
	if err != nil {
		t.Fatalf("expected valid PNG bytes with bad ext to be normalized, got: %v", err)
	}
	if !strings.HasSuffix(rel2, ".png") {
		t.Fatalf("expected forced .png extension, got: %s", rel2)
	}

	// 3. PDF allowed in berkas_pendaftaran, rejected in template_piagam
	if relPdf, err := st.SaveDataURI("berkas_pendaftaran", "Duta", "ktp.pdf", validPDF); err != nil || !strings.HasSuffix(relPdf, ".pdf") {
		t.Fatalf("expected PDF allowed in berkas_pendaftaran, got rel=%s err=%v", relPdf, err)
	}
	if _, err := st.SaveDataURI("template_piagam", "Piagam", "blangko.pdf", validPDF); err == nil {
		t.Fatal("expected PDF to be rejected in template_piagam")
	}

	// 4. text/plain, text/html, svg must be rejected in both directories
	for _, tc := range []struct {
		name, sub, fn, data string
	}{
		{"txt_piagam", "template_piagam", "hack.txt", txtFile},
		{"html_piagam", "template_piagam", "xss.html", htmlFile},
		{"svg_piagam", "template_piagam", "xss.svg", svgFile},
		{"html_berkas", "berkas_pendaftaran", "xss.html", htmlFile},
		{"txt_berkas", "berkas_pendaftaran", "note.txt", txtFile},
	} {
		if _, err := st.SaveDataURI(tc.sub, "Test", tc.fn, tc.data); err == nil {
			t.Fatalf("expected %s to be rejected (AW-37)", tc.name)
		}
	}
}
