package fileutil

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

type JSONReader struct {
	mu       sync.Mutex
	path     string
	file     *os.File
	decoder  *json.Decoder
	started  bool
	closed   bool
	records  int64
}

type JSONReadResult struct {
	Records  int64
	Fields   map[string]interface{}
	RawValue json.RawMessage
}

func NewJSONReader(path string) (*JSONReader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("json_reader: open file: %w", err)
	}

	r := &JSONReader{
		path:    path,
		file:    f,
		decoder: json.NewDecoder(f),
	}

	return r, nil
}

func (r *JSONReader) ReadNext() (*JSONReadResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return nil, fmt.Errorf("json_reader: reader is closed")
	}

	if !r.started {
		if err := r.skipArrayStart(); err != nil {
			return nil, err
		}
		r.started = true
	}

	var raw json.RawMessage
	if err := r.decoder.Decode(&raw); err != nil {
		if err == io.EOF {
			return nil, io.EOF
		}
		if isEndArray(err) {
			return nil, io.EOF
		}
		return nil, fmt.Errorf("json_reader: decode line %d: %w", r.records+1, err)
	}

	r.records++

	var obj map[string]interface{}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return &JSONReadResult{
			Records:  r.records,
			RawValue: raw,
		}, nil
	}

	return &JSONReadResult{
		Records:  r.records,
		Fields:   obj,
		RawValue: raw,
	}, nil
}

func (r *JSONReader) ReadAll() ([]map[string]interface{}, error) {
	var results []map[string]interface{}
	for {
		res, err := r.ReadNext()
		if err == io.EOF {
			break
		}
		if err != nil {
			return results, err
		}
		if res != nil && res.Fields != nil {
			results = append(results, res.Fields)
		}
	}
	return results, nil
}

func (r *JSONReader) ReadAsArray() ([]map[string]interface{}, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return nil, fmt.Errorf("json_reader: reader is closed")
	}

	var arr []map[string]interface{}
	if err := r.decoder.Decode(&arr); err != nil {
		if err == io.EOF {
			return nil, io.EOF
		}
		return nil, fmt.Errorf("json_reader: decode array: %w", err)
	}
	r.records = int64(len(arr))
	r.closed = true
	_ = r.file.Close()
	return arr, nil
}

func (r *JSONReader) RecordsCount() int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.records
}

func (r *JSONReader) Close() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.closed {
		return nil
	}
	r.closed = true
	if r.file != nil {
		return r.file.Close()
	}
	return nil
}

func (r *JSONReader) skipArrayStart() error {
	var token json.Token
	for {
		tok, err := r.decoder.Token()
		if err != nil {
			if err == io.EOF {
				return fmt.Errorf("json_reader: empty file")
			}
			return fmt.Errorf("json_reader: read token: %w", err)
		}
		token = tok
		if delim, ok := token.(json.Delim); ok {
			if delim == '[' {
				return nil
			}
			if delim == '{' {
				r.decoder.More()
				return nil
			}
		}
	}
}

func isEndArray(err error) bool {
	if err == nil {
		return false
	}
	if err == io.EOF {
		return true
	}
	return strings.Contains(err.Error(), "unexpected end of JSON input") ||
		strings.Contains(err.Error(), "invalid character ']'")
}

func ExtractField(obj map[string]interface{}, field string) (interface{}, bool) {
	parts := strings.Split(field, ".")
	current := interface{}(obj)

	for _, part := range parts {
		m, ok := current.(map[string]interface{})
		if !ok {
			return nil, false
		}
		val, exists := m[part]
		if !exists {
			return nil, false
		}
		current = val
	}

	return current, true
}

func ExtractStringField(obj map[string]interface{}, field string) (string, bool) {
	v, ok := ExtractField(obj, field)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func ExtractIntField(obj map[string]interface{}, field string) (int64, bool) {
	v, ok := ExtractField(obj, field)
	if !ok {
		return 0, false
	}
	switch val := v.(type) {
	case float64:
		return int64(val), true
	case int64:
		return val, true
	case json.Number:
		n, err := val.Int64()
		if err != nil {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

func FlattenJSON(obj map[string]interface{}, prefix string) map[string]interface{} {
	result := make(map[string]interface{})

	for k, v := range obj {
		key := k
		if prefix != "" {
			key = prefix + "." + k
		}

		switch val := v.(type) {
		case map[string]interface{}:
			flattened := FlattenJSON(val, key)
			for fk, fv := range flattened {
				result[fk] = fv
			}
		default:
			result[key] = val
		}
	}

	return result
}

func CountJSONRecords(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("json_reader: open for count: %w", err)
	}
	defer f.Close()

	decoder := json.NewDecoder(f)

	var count int64
	token, err := decoder.Token()
	if err != nil {
		return 0, fmt.Errorf("json_reader: read first token: %w", err)
	}

	if delim, ok := token.(json.Delim); ok && delim == '[' {
		for decoder.More() {
			var raw json.RawMessage
			if err := decoder.Decode(&raw); err != nil {
				break
			}
			count++
		}
	} else {
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err == nil {
			count = 1
		}
	}

	return count, nil
}
