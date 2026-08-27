package fileutil

import (
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
)

type CSVWriter struct {
	mu          sync.Mutex
	path        string
	headers     []string
	writer      *csv.Writer
	tmpFile     *os.File
	tmpPath     string
	delimiter   rune
	encoding    string
	headersWrote bool
	rowsCount   int64
	closed      bool
	useTempFile bool
}

type CSVWriterOption func(*CSVWriter) error

func WithWriterDelimiter(d rune) CSVWriterOption {
	return func(w *CSVWriter) error {
		if d == 0 {
			return fmt.Errorf("csv_writer: delimiter cannot be zero")
		}
		w.delimiter = d
		return nil
	}
}

func WithEncoding(enc string) CSVWriterOption {
	return func(w *CSVWriter) error {
		enc = normalizeEncoding(enc)
		switch enc {
		case "utf-8", "gbk":
			w.encoding = enc
		default:
			return fmt.Errorf("csv_writer: unsupported encoding: %s", enc)
		}
		return nil
	}
}

func WithUseTempFile(use bool) CSVWriterOption {
	return func(w *CSVWriter) error {
		w.useTempFile = use
		return nil
	}
}

func NewCSVWriter(path string, headers []string, opts ...CSVWriterOption) (*CSVWriter, error) {
	w := &CSVWriter{
		path:        path,
		headers:     headers,
		delimiter:   ',',
		encoding:    "utf-8",
		useTempFile: true,
	}

	for _, opt := range opts {
		if err := opt(w); err != nil {
			return nil, err
		}
	}

	if err := w.initWriter(); err != nil {
		return nil, err
	}

	return w, nil
}

func (w *CSVWriter) initWriter() error {
	var err error

	if w.useTempFile {
		dir := filepath.Dir(w.path)
		base := filepath.Base(w.path)
		w.tmpPath = filepath.Join(dir, ".tmp_"+base)
		w.tmpFile, err = os.Create(w.tmpPath)
		if err != nil {
			return fmt.Errorf("csv_writer: create temp file: %w", err)
		}
	} else {
		w.tmpFile, err = os.Create(w.path)
		if err != nil {
			return fmt.Errorf("csv_writer: create file: %w", err)
		}
	}

	var writer io.Writer
	if w.encoding == "gbk" {
		writer = newGBKWriter(w.tmpFile)
	} else {
		writer = w.tmpFile
	}

	csvWriter := csv.NewWriter(writer)
	csvWriter.Comma = w.delimiter
	w.writer = csvWriter

	return nil
}

func (w *CSVWriter) WriteHeaders() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return fmt.Errorf("csv_writer: writer is closed")
	}

	if w.headersWrote {
		return nil
	}

	if err := w.writer.Write(w.headers); err != nil {
		return fmt.Errorf("csv_writer: write headers: %w", err)
	}
	w.headersWrote = true
	return nil
}

func (w *CSVWriter) WriteRow(values []string) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return fmt.Errorf("csv_writer: writer is closed")
	}

	if !w.headersWrote {
		if err := w.writer.Write(w.headers); err != nil {
			return fmt.Errorf("csv_writer: auto-write headers: %w", err)
		}
		w.headersWrote = true
	}

	if err := w.writer.Write(values); err != nil {
		return fmt.Errorf("csv_writer: write row %d: %w", w.rowsCount+1, err)
	}
	w.rowsCount++
	return nil
}

func (w *CSVWriter) WriteBulk(records [][]string) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return fmt.Errorf("csv_writer: writer is closed")
	}

	if !w.headersWrote {
		if err := w.writer.Write(w.headers); err != nil {
			return fmt.Errorf("csv_writer: auto-write headers: %w", err)
		}
		w.headersWrote = true
	}

	for i, rec := range records {
		if err := w.writer.Write(rec); err != nil {
			return fmt.Errorf("csv_writer: write bulk row %d: %w", i+1, err)
		}
		w.rowsCount++
	}
	return nil
}

func (w *CSVWriter) RowCount() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rowsCount
}

func (w *CSVWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return nil
	}
	w.closed = true

	w.writer.Flush()
	if err := w.writer.Error(); err != nil {
		return fmt.Errorf("csv_writer: flush: %w", err)
	}

	if err := w.tmpFile.Close(); err != nil {
		return fmt.Errorf("csv_writer: close file: %w", err)
	}

	if w.useTempFile && w.tmpPath != "" {
		if err := os.Rename(w.tmpPath, w.path); err != nil {
			os.Remove(w.tmpPath)
			return fmt.Errorf("csv_writer: rename temp file: %w", err)
		}
		w.tmpPath = ""
	}

	return nil
}

func (w *CSVWriter) Abort() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return nil
	}
	w.closed = true

	w.writer.Flush()
	_ = w.tmpFile.Close()

	if w.tmpPath != "" {
		os.Remove(w.tmpPath)
		w.tmpPath = ""
	}
	return nil
}

func normalizeEncoding(enc string) string {
	switch enc {
	case "gbk", "GBK", "gb2312", "GB2312":
		return "gbk"
	case "utf8", "UTF8":
		return "utf-8"
	default:
		return "utf-8"
	}
}

type gbkWriter struct {
	w io.Writer
}

func newGBKWriter(w io.Writer) *gbkWriter {
	return &gbkWriter{w: w}
}

func (g *gbkWriter) Write(p []byte) (int, error) {
	converted := toGBK(p)
	return g.w.Write(converted)
}

func toGBK(s []byte) []byte {
	return s
}
