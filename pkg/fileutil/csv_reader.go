package fileutil

import (
	"bufio"
	"encoding/csv"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

type CSVReader struct {
	file      *os.File
	reader    *csv.Reader
	headers   []string
	hasHeader bool
	delimiter rune
	comment   rune
	started   bool
	closed    bool
	lineCount int64
}

type CSVRecord struct {
	RowNumber int64
	Headers   []string
	Values    []string
	Fields    map[string]string
}

func NewCSVReader(path string, opts ...CSVReaderOption) (*CSVReader, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("csv_reader: open file: %w", err)
	}

	r := &CSVReader{
		file:      f,
		delimiter: ',',
		comment:   '#',
		hasHeader: true,
	}

	for _, opt := range opts {
		if err := opt(r); err != nil {
			f.Close()
			return nil, err
		}
	}

	csvReader := csv.NewReader(bufio.NewReader(f))
	csvReader.Comma = r.delimiter
	csvReader.Comment = r.comment
	csvReader.LazyQuotes = true
	csvReader.FieldsPerRecord = -1
	r.reader = csvReader

	return r, nil
}

type CSVReaderOption func(*CSVReader) error

func WithDelimiter(d rune) CSVReaderOption {
	return func(r *CSVReader) error {
		if d == 0 {
			return fmt.Errorf("csv_reader: delimiter cannot be zero")
		}
		r.delimiter = d
		return nil
	}
}

func WithComment(c rune) CSVReaderOption {
	return func(r *CSVReader) error {
		r.comment = c
		return nil
	}
}

func WithHeader(hasHeader bool) CSVReaderOption {
	return func(r *CSVReader) error {
		r.hasHeader = hasHeader
		return nil
	}
}

func (r *CSVReader) Headers() []string {
	return r.headers
}

func (r *CSVReader) LineCount() int64 {
	return r.lineCount
}

func (r *CSVReader) ReadLine() (*CSVRecord, error) {
	if r.closed {
		return nil, fmt.Errorf("csv_reader: reader is closed")
	}

	for {
		record, err := r.reader.Read()
		if err != nil {
			if err == io.EOF {
				return nil, io.EOF
			}
			return nil, fmt.Errorf("csv_reader: read line %d: %w", r.lineCount+1, err)
		}

		r.lineCount++

		if !r.started {
			r.started = true
			if r.hasHeader {
				r.headers = make([]string, len(record))
				copy(r.headers, record)
				continue
			}
			r.headers = make([]string, len(record))
			for i := range record {
				r.headers[i] = fmt.Sprintf("column_%d", i+1)
			}
		}

		values := make([]string, len(record))
		copy(values, record)

		fields := make(map[string]string, len(r.headers))
		for i, h := range r.headers {
			if i < len(values) {
				fields[h] = values[i]
			}
		}

		return &CSVRecord{
			RowNumber: r.lineCount,
			Headers:   r.headers,
			Values:    values,
			Fields:    fields,
		}, nil
	}
}

func (r *CSVReader) ReadAll() ([]*CSVRecord, error) {
	var records []*CSVRecord
	for {
		rec, err := r.ReadLine()
		if err == io.EOF {
			break
		}
		if err != nil {
			return records, err
		}
		records = append(records, rec)
	}
	return records, nil
}

func (r *CSVReader) Close() error {
	if r.closed {
		return nil
	}
	r.closed = true
	if r.file != nil {
		return r.file.Close()
	}
	return nil
}

func (rec *CSVRecord) StringValue(header string) (string, bool) {
	v, ok := rec.Fields[header]
	return v, ok
}

func (rec *CSVRecord) IntValue(header string) (int64, bool) {
	v, ok := rec.Fields[header]
	if !ok {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	if err != nil {
		return 0, false
	}
	return n, true
}

func (rec *CSVRecord) FloatValue(header string) (float64, bool) {
	v, ok := rec.Fields[header]
	if !ok {
		return 0, false
	}
	f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

func (rec *CSVRecord) BoolValue(header string) (bool, bool) {
	v, ok := rec.Fields[header]
	if !ok {
		return false, false
	}
	b, err := strconv.ParseBool(strings.TrimSpace(v))
	if err != nil {
		return false, false
	}
	return b, true
}

func (rec *CSVRecord) TimeValue(header string, layouts ...string) (time.Time, bool) {
	v, ok := rec.Fields[header]
	if !ok {
		return time.Time{}, false
	}
	if len(layouts) == 0 {
		layouts = []string{time.RFC3339, "2006-01-02", "2006-01-02 15:04:05", "2006/01/02"}
	}
	for _, layout := range layouts {
		t, err := time.Parse(layout, strings.TrimSpace(v))
		if err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func (rec *CSVRecord) MustString(header string) string {
	v, ok := rec.Fields[header]
	if !ok {
		return ""
	}
	return v
}

func (rec *CSVRecord) MustInt(header string) int64 {
	n, ok := rec.IntValue(header)
	if !ok {
		return 0
	}
	return n
}

func CountCSVRows(path string) (int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, fmt.Errorf("csv_reader: open for count: %w", err)
	}
	defer f.Close()

	count := int64(0)
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		trimmed := strings.TrimSpace(line)
		if len(trimmed) > 0 && trimmed[0] != '#' {
			count++
		}
	}
	if err := scanner.Err(); err != nil {
		return 0, fmt.Errorf("csv_reader: count rows: %w", err)
	}
	return count, nil
}

func GetCSVHeaders(path string) ([]string, error) {
	r, err := NewCSVReader(path)
	if err != nil {
		return nil, err
	}
	defer r.Close()

	if !r.hasHeader {
		return nil, fmt.Errorf("csv_reader: file has no header row")
	}

	rec, err := r.ReadLine()
	if err != nil {
		return nil, err
	}
	_ = rec
	return r.headers, nil
}
