package service

import (
	"encoding/base64"
	"fmt"
	"mime"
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
	if len(decoded) > 5*1024*1024 {
		return "", fmt.Errorf("ukuran file melebihi batas 5 MB")
	}

	safePrefix := reUnsafeFilename.ReplaceAllString(strings.ReplaceAll(prefix, " ", "_"), "_")
	safeFile := reUnsafeFilename.ReplaceAllString(security.SanitizeText(fileName, 50), "_")
	if safeFile == "" {
		safeFile = "file.bin"
	}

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
