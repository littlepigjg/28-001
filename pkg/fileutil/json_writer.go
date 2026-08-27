package fileutil

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

type JSONWriter struct {
	mu       sync.Mutex
	path     string
	file     *os.File
	encoder  *json.Encoder
	tmpPath  string
	useTmp   bool
	pretty   bool
	started  bool
	closed   bool
	recCount int64
	hasData  bool
}

type JSONWriterOption func(*JSONWriter) error

func WithPrettyPrint(pretty bool) JSONWriterOption {
	return func(w *JSONWriter) error {
		w.pretty = pretty
		return nil
	}
}

func WithJSONTempFile(use bool) JSONWriterOption {
	return func(w *JSONWriter) error {
		w.useTmp = use
		return nil
	}
}

func NewJSONWriter(path string, opts ...JSONWriterOption) (*JSONWriter, error) {
	w := &JSONWriter{
		path:   path,
		useTmp: true,
		pretty: false,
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

func (w *JSONWriter) initWriter() error {
	var err error

	if w.useTmp {
		dir := filepath.Dir(w.path)
		base := filepath.Base(w.path)
		w.tmpPath = filepath.Join(dir, ".tmp_"+base)
		w.file, err = os.Create(w.tmpPath)
		if err != nil {
			return fmt.Errorf("json_writer: create temp file: %w", err)
		}
	} else {
		w.file, err = os.Create(w.path)
		if err != nil {
			return fmt.Errorf("json_writer: create file: %w", err)
		}
	}

	w.encoder = json.NewEncoder(w.file)
	if w.pretty {
		w.encoder.SetIndent("", "  ")
	}

	return nil
}

func (w *JSONWriter) WriteRecord(data interface{}) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return fmt.Errorf("json_writer: writer is closed")
	}

	if !w.started {
		if _, err := fmt.Fprint(w.file, "[\n"); err != nil {
			return fmt.Errorf("json_writer: write array start: %w", err)
		}
		w.started = true
	}

	if w.hasData {
		if _, err := fmt.Fprint(w.file, ",\n"); err != nil {
			return fmt.Errorf("json_writer: write separator: %w", err)
		}
	}

	if w.pretty {
		dataBytes, err := json.MarshalIndent(data, "", "  ")
		if err != nil {
			return fmt.Errorf("json_writer: marshal record: %w", err)
		}
		indented := indentJSON(dataBytes, "  ")
		if _, err := w.file.WriteString(indented); err != nil {
			return fmt.Errorf("json_writer: write record: %w", err)
		}
	} else {
		if err := w.encoder.Encode(data); err != nil {
			return fmt.Errorf("json_writer: encode record %d: %w", w.recCount+1, err)
		}
	}

	w.recCount++
	w.hasData = true
	return nil
}

func (w *JSONWriter) WriteBulk(records []interface{}) error {
	for _, rec := range records {
		if err := w.WriteRecord(rec); err != nil {
			return err
		}
	}
	return nil
}

func (w *JSONWriter) WriteArray(data []interface{}) error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return fmt.Errorf("json_writer: writer is closed")
	}

	enc := json.NewEncoder(w.file)
	if w.pretty {
		enc.SetIndent("", "  ")
	}

	if err := enc.Encode(data); err != nil {
		return fmt.Errorf("json_writer: write array: %w", err)
	}

	w.hasData = true
	w.started = true
	w.recCount = int64(len(data))
	return nil
}

func (w *JSONWriter) RecordCount() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.recCount
}

func (w *JSONWriter) EstimateSize(records []interface{}) (int64, error) {
	var total int64
	for _, rec := range records {
		data, err := json.Marshal(rec)
		if err != nil {
			return 0, fmt.Errorf("json_writer: estimate size: %w", err)
		}
		total += int64(len(data))
	}
	return total, nil
}

func (w *JSONWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return nil
	}
	w.closed = true

	if w.started {
		if _, err := fmt.Fprint(w.file, "\n]\n"); err != nil {
			return fmt.Errorf("json_writer: write array end: %w", err)
		}
	}

	if err := w.file.Close(); err != nil {
		return fmt.Errorf("json_writer: close file: %w", err)
	}

	if w.useTmp && w.tmpPath != "" {
		if err := os.Rename(w.tmpPath, w.path); err != nil {
			os.Remove(w.tmpPath)
			return fmt.Errorf("json_writer: rename temp file: %w", err)
		}
		w.tmpPath = ""
	}

	return nil
}

func (w *JSONWriter) Abort() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return nil
	}
	w.closed = true

	_ = w.file.Close()

	if w.tmpPath != "" {
		os.Remove(w.tmpPath)
		w.tmpPath = ""
	}
	return nil
}

func indentJSON(data []byte, indent string) string {
	var result []byte
	var level int
	inString := false
	escape := false

	for i := 0; i < len(data); i++ {
		c := data[i]

		if escape {
			result = append(result, c)
			escape = false
			continue
		}

		if c == '\\' && inString {
			result = append(result, c)
			escape = true
			continue
		}

		if c == '"' {
			inString = !inString
			result = append(result, c)
			continue
		}

		if inString {
			result = append(result, c)
			continue
		}

		switch c {
		case '{', '[':
			result = append(result, c)
			level++
			result = append(result, '\n')
			for j := 0; j < level; j++ {
				result = append(result, []byte(indent)...)
			}
		case '}', ']':
			level--
			result = append(result, '\n')
			for j := 0; j < level; j++ {
				result = append(result, []byte(indent)...)
			}
			result = append(result, c)
		case ',':
			result = append(result, c)
			result = append(result, '\n')
			for j := 0; j < level; j++ {
				result = append(result, []byte(indent)...)
			}
		case ':':
			result = append(result, c, ' ')
		case ' ':
		default:
			result = append(result, c)
		}
	}

	return string(result)
}

func WriteJSONFile(path string, data interface{}, pretty bool) error {
	w, err := NewJSONWriter(path, WithPrettyPrint(pretty), WithJSONTempFile(true))
	if err != nil {
		return err
	}
	defer w.Close()

	if err := w.WriteArray([]interface{}{data}); err != nil {
		return err
	}

	return w.Close()
}
