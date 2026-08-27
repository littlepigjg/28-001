package fileutil

import (
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
)

type FileType string

const (
	FileTypeCSV  FileType = "csv"
	FileTypeJSON FileType = "json"
	FileTypeXLSX FileType = "xlsx"
	FileTypeUnknown FileType = "unknown"
)

type FileInfo struct {
	Name     string
	Size     int64
	Type     FileType
	MIMEType string
	Path     string
}

func DetectFileTypeByExtension(filename string) FileType {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".csv":
		return FileTypeCSV
	case ".json":
		return FileTypeJSON
	case ".xlsx", ".xls":
		return FileTypeXLSX
	default:
		return FileTypeUnknown
	}
}

func DetectMIMEType(filename string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".csv":
		return "text/csv"
	case ".json":
		return "application/json"
	case ".xlsx":
		return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	case ".xls":
		return "application/vnd.ms-excel"
	case ".txt":
		return "text/plain"
	case ".xml":
		return "application/xml"
	default:
		return "application/octet-stream"
	}
}

func DetectFileType(path string) (*FileInfo, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("io: stat file: %w", err)
	}

	if info.IsDir() {
		return nil, fmt.Errorf("io: path is a directory: %s", path)
	}

	name := info.Name()
	return &FileInfo{
		Name:     name,
		Size:     info.Size(),
		Type:     DetectFileTypeByExtension(name),
		MIMEType: DetectMIMEType(name),
		Path:     path,
	}, nil
}

func ValidateFileSize(path string, maxSize int64) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("io: stat for size validation: %w", err)
	}

	if info.Size() > maxSize {
		return fmt.Errorf("io: file size %d exceeds max allowed %d", info.Size(), maxSize)
	}
	return nil
}

func ValidateFileType(path string, allowedTypes ...FileType) error {
	fileType := DetectFileTypeByExtension(path)
	for _, t := range allowedTypes {
		if fileType == t {
			return nil
		}
	}
	return fmt.Errorf("io: file type %s is not allowed, allowed: %v", fileType, allowedTypes)
}

func SaveMultipartFile(fh *multipart.FileHeader, dir string) (string, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("io: create upload dir: %w", err)
	}

	ext := filepath.Ext(fh.Filename)
	tmpFile, err := os.CreateTemp(dir, "upload_*"+ext)
	if err != nil {
		return "", fmt.Errorf("io: create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()

	src, err := fh.Open()
	if err != nil {
		tmpFile.Close()
		os.Remove(tmpPath)
		return "", fmt.Errorf("io: open uploaded file: %w", err)
	}

	if _, err := io.Copy(tmpFile, src); err != nil {
		src.Close()
		tmpFile.Close()
		os.Remove(tmpPath)
		return "", fmt.Errorf("io: save uploaded file: %w", err)
	}

	src.Close()
	if err := tmpFile.Close(); err != nil {
		os.Remove(tmpPath)
		return "", fmt.Errorf("io: close temp file: %w", err)
	}

	return tmpPath, nil
}

func CreateTempFile(dir, prefix, suffix string) (string, *os.File, error) {
	if dir == "" {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", nil, fmt.Errorf("io: create temp dir: %w", err)
	}

	tmpFile, err := os.CreateTemp(dir, prefix+"*"+suffix)
	if err != nil {
		return "", nil, fmt.Errorf("io: create temp file: %w", err)
	}

	return tmpFile.Name(), tmpFile, nil
}

func WriteTempData(dir, prefix string, data []byte) (string, error) {
	if dir == "" {
		dir = os.TempDir()
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("io: create temp dir: %w", err)
	}

	tmpFile, err := os.CreateTemp(dir, prefix+"*")
	if err != nil {
		return "", fmt.Errorf("io: create temp file: %w", err)
	}
	tmpPath := tmpFile.Name()

	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		os.Remove(tmpPath)
		return "", fmt.Errorf("io: write temp data: %w", err)
	}

	if err := tmpFile.Close(); err != nil {
		os.Remove(tmpPath)
		return "", fmt.Errorf("io: close temp file: %w", err)
	}

	return tmpPath, nil
}

func CleanupTempFile(path string) error {
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("io: remove temp file: %w", err)
	}
	return nil
}

func CleanupTempDir(dir string) error {
	if dir == "" {
		return nil
	}
	if err := os.RemoveAll(dir); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("io: remove temp dir: %w", err)
	}
	return nil
}

func EnsureDir(path string) error {
	return os.MkdirAll(path, 0o750)
}

func FileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func IsDirectory(path string) bool {
	info, err := os.Stat(path)
	if err != nil {
		return false
	}
	return info.IsDir()
}

func GetFileSize(path string) (int64, error) {
	info, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("io: stat file size: %w", err)
	}
	if info.IsDir() {
		return 0, fmt.Errorf("io: path is a directory")
	}
	return info.Size(), nil
}

func SafeJoinPath(base string, elem string) string {
	cleanBase := filepath.Clean(base)
	cleanPath := filepath.Join(cleanBase, elem)

	absBase, err := filepath.Abs(cleanBase)
	if err != nil {
		return cleanPath
	}

	absPath, err := filepath.Abs(cleanPath)
	if err != nil {
		return cleanPath
	}

	if !strings.HasPrefix(absPath, absBase) {
		return ""
	}

	return cleanPath
}

func FileTypeFromPath(path string) FileType {
	return DetectFileTypeByExtension(path)
}

func IsAllowedFileType(path string, allowedTypes ...FileType) bool {
	fileType := DetectFileTypeByExtension(path)
	for _, t := range allowedTypes {
		if fileType == t {
			return true
		}
	}
	return false
}
