package service

import (
	"encoding/base64"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"kitadutazakat/internal/security"
)

var reUnsafeFilename = regexp.MustCompile(`[^a-zA-Z0-9._-]+`)

type LocalStorage struct {
	BaseDir string
}

func NewLocalStorage(baseDir string) *LocalStorage {
	_ = os.MkdirAll(filepath.Join(baseDir, "berkas_pendaftaran"), 0755)
	_ = os.MkdirAll(filepath.Join(baseDir, "template_piagam"), 0755)
	return &LocalStorage{BaseDir: baseDir}
}

func (s *LocalStorage) SaveDataURI(subDir, prefix, fileName, dataURI string) (string, error) {
	commaIdx := strings.IndexByte(dataURI, ',')
	if commaIdx < 0 {
		return "", fmt.Errorf("format data base64 tidak valid")
	}
	rawB64 := dataURI[commaIdx+1:]
	decoded, err := base64.StdEncoding.DecodeString(rawB64)
	if err != nil {
		return "", fmt.Errorf("gagal decode base64: %w", err)
	}
	if len(decoded) == 0 {
		return "", fmt.Errorf("file kosong tidak dapat diunggah")
	}
	if len(decoded) > 5*1024*1024 {
		return "", fmt.Errorf("ukuran file melebihi batas 5 MB")
	}

	// Validate actual file content via magic bytes (AW-37: prevent unrestricted file upload / Stored XSS)
	detectedMime := strings.ToLower(strings.TrimSpace(strings.Split(http.DetectContentType(decoded), ";")[0]))
	var safeExt string
	switch detectedMime {
	case "image/png":
		safeExt = ".png"
	case "image/jpeg":
		safeExt = ".jpg"
	case "image/webp":
		safeExt = ".webp"
	case "application/pdf":
		if strings.EqualFold(strings.TrimSpace(subDir), "template_piagam") {
			return "", fmt.Errorf("format file piagam tidak didukung (hanya gambar PNG, JPG, atau WebP yang diizinkan)")
		}
		safeExt = ".pdf"
	default:
		if strings.EqualFold(strings.TrimSpace(subDir), "template_piagam") {
			return "", fmt.Errorf("format file piagam tidak didukung (%s; hanya gambar PNG, JPG, atau WebP yang diizinkan)", detectedMime)
		}
		return "", fmt.Errorf("format berkas tidak didukung (%s; hanya gambar PNG/JPG/WebP atau PDF yang diizinkan)", detectedMime)
	}

	safePrefix := reUnsafeFilename.ReplaceAllString(strings.ReplaceAll(prefix, " ", "_"), "_")
	safeFile := reUnsafeFilename.ReplaceAllString(security.SanitizeText(fileName, 50), "_")
	baseNoExt := strings.TrimSuffix(safeFile, filepath.Ext(safeFile))
	baseNoExt = strings.Trim(baseNoExt, "._-")
	if baseNoExt == "" {
		baseNoExt = "file"
	}
	safeFile = baseNoExt + safeExt

	finalName := fmt.Sprintf("%s_%d_%s", safePrefix, time.Now().UnixMilli(), safeFile)
	dir := filepath.Join(s.BaseDir, subDir)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}

	fullPath := filepath.Join(dir, finalName)
	if err := os.WriteFile(fullPath, decoded, 0644); err != nil {
		return "", err
	}

	return filepath.ToSlash(filepath.Join(subDir, finalName)), nil
}

func (s *LocalStorage) ReadAsDataURI(relPath string) (string, error) {
	p := strings.TrimSpace(relPath)
	if p == "" || p == "-" {
		return "", nil
	}
	cleanRel := filepath.Clean(filepath.FromSlash(p))
	if strings.HasPrefix(cleanRel, "..") || filepath.IsAbs(cleanRel) {
		return "", fmt.Errorf("path tidak valid")
	}
	fullPath := filepath.Join(s.BaseDir, cleanRel)
	data, err := os.ReadFile(fullPath)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(filepath.Ext(fullPath))
	mimeType := mime.TypeByExtension(ext)
	if mimeType == "" {
		mimeType = "image/png"
	}
	return fmt.Sprintf("data:%s;base64,%s", mimeType, base64.StdEncoding.EncodeToString(data)), nil
}
