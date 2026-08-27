package compressor

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"time"
)

var (
	ErrEmptyInput     = errors.New("input data cannot be empty")
	ErrCompressFailed = errors.New("compression failed")
	ErrDecompressFailed = errors.New("decompression failed")
	ErrEstimationFailed = errors.New("size estimation failed")
)

const (
	LevelDefault   = gzip.DefaultCompression
	LevelBestSpeed = gzip.BestSpeed
	LevelBestCompression = gzip.BestCompression
	LevelHuffmanOnly = gzip.HuffmanOnly

	MinCompressRatio = 0.1
	MaxCompressedSize = 500 * 1024 * 1024
)

type Compressor struct {
	level         int
	bufferSize    int
	estimateRatio float64
}

func New() *Compressor {
	return &Compressor{
		level:         LevelDefault,
		bufferSize:    65536,
		estimateRatio: 0.5,
	}
}

func NewWithLevel(level int) (*Compressor, error) {
	switch level {
	case LevelBestSpeed, LevelDefault, LevelBestCompression, LevelHuffmanOnly:
	default:
		return nil, fmt.Errorf("invalid compression level: %d", level)
	}
	return &Compressor{
		level:         level,
		bufferSize:    65536,
		estimateRatio: 0.5,
	}, nil
}

func (c *Compressor) SetLevel(level int) error {
	switch level {
	case LevelBestSpeed, LevelDefault, LevelBestCompression, LevelHuffmanOnly:
		c.level = level
		return nil
	default:
		return fmt.Errorf("invalid compression level: %d", level)
	}
}

func (c *Compressor) SetBufferSize(size int) error {
	if size < 1024 {
		return fmt.Errorf("buffer size too small: %d, minimum 1024", size)
	}
	if size > 67108864 {
		return fmt.Errorf("buffer size too large: %d, maximum 64MB", size)
	}
	c.bufferSize = size
	return nil
}

func (c *Compressor) Level() int {
	return c.level
}

type CompressResult struct {
	OriginalSize   int     `json:"originalSize"`
	CompressedSize int     `json:"compressedSize"`
	Ratio          float64 `json:"ratio"`
	Level          int     `json:"level"`
	DurationMs     int64   `json:"durationMs"`
	Data           []byte  `json:"-"`
}

type DecompressResult struct {
	CompressedSize int     `json:"compressedSize"`
	OriginalSize   int     `json:"originalSize"`
	DurationMs     int64   `json:"durationMs"`
	Data           []byte  `json:"-"`
}

type SizeEstimate struct {
	OriginalSize     int     `json:"originalSize"`
	EstimatedCompressed int `json:"estimatedCompressed"`
	EstimatedRatio   float64 `json:"estimatedRatio"`
	Confidence       string  `json:"confidence"`
}

func (c *Compressor) Compress(data []byte) (*CompressResult, error) {
	if len(data) == 0 {
		return nil, ErrEmptyInput
	}

	startTime := time.Now()

	var buf bytes.Buffer
	gzWriter, err := gzip.NewWriterLevel(&buf, c.level)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrCompressFailed, err)
	}

	if _, err := gzWriter.Write(data); err != nil {
		return nil, fmt.Errorf("%w: write failed: %v", ErrCompressFailed, err)
	}

	if err := gzWriter.Close(); err != nil {
		return nil, fmt.Errorf("%w: close failed: %v", ErrCompressFailed, err)
	}

	compressed := buf.Bytes()
	originalSize := len(data)
	compressedSize := len(compressed)

	ratio := 1.0
	if originalSize > 0 {
		ratio = float64(compressedSize) / float64(originalSize)
	}

	return &CompressResult{
		OriginalSize:   originalSize,
		CompressedSize: compressedSize,
		Ratio:          ratio,
		Level:          c.level,
		DurationMs:     time.Since(startTime).Milliseconds(),
		Data:           compressed,
	}, nil
}

func (c *Compressor) CompressToReader(data []byte) (*bytes.Reader, int64, error) {
	result, err := c.Compress(data)
	if err != nil {
		return nil, 0, err
	}
	reader := bytes.NewReader(result.Data)
	return reader, int64(result.CompressedSize), nil
}

func (c *Compressor) CompressToBuffer(data []byte) (*bytes.Buffer, error) {
	result, err := c.Compress(data)
	if err != nil {
		return nil, err
	}
	return bytes.NewBuffer(result.Data), nil
}

func (c *Compressor) Decompress(compressedData []byte) (*DecompressResult, error) {
	if len(compressedData) == 0 {
		return nil, ErrEmptyInput
	}

	startTime := time.Now()

	reader := bytes.NewReader(compressedData)
	gzReader, err := gzip.NewReader(reader)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecompressFailed, err)
	}
	defer gzReader.Close()

	var buf bytes.Buffer
	buf.Grow(len(compressedData) * 3)

	if _, err := io.Copy(&buf, gzReader); err != nil {
		return nil, fmt.Errorf("%w: read failed: %v", ErrDecompressFailed, err)
	}

	data := buf.Bytes()

	return &DecompressResult{
		CompressedSize: len(compressedData),
		OriginalSize:   len(data),
		DurationMs:     time.Since(startTime).Milliseconds(),
		Data:           data,
	}, nil
}

func (c *Compressor) DecompressFromReader(reader io.Reader) ([]byte, error) {
	gzReader, err := gzip.NewReader(reader)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecompressFailed, err)
	}
	defer gzReader.Close()

	var buf bytes.Buffer
	buf.Grow(c.bufferSize)

	if _, err := io.Copy(&buf, gzReader); err != nil {
		return nil, fmt.Errorf("%w: read failed: %v", ErrDecompressFailed, err)
	}

	return buf.Bytes(), nil
}

func (c *Compressor) EstimateSize(data []byte) (*SizeEstimate, error) {
	if len(data) == 0 {
		return nil, ErrEmptyInput
	}

	ratio := c.estimateRatio
	estimatedCompressed := int(float64(len(data)) * ratio)

	confidence := "low"
	if len(data) > 10000 {
		confidence = "medium"
	}
	if len(data) > 100000 {
		confidence = "high"
	}

	return &SizeEstimate{
		OriginalSize:       len(data),
		EstimatedCompressed: estimatedCompressed,
		EstimatedRatio:     ratio,
		Confidence:         confidence,
	}, nil
}

func (c *Compressor) EstimateRatioFromSample(data []byte, sampleSize int) float64 {
	if len(data) == 0 {
		return c.estimateRatio
	}

	if sampleSize <= 0 || sampleSize > len(data) {
		sampleSize = len(data)
		if sampleSize > 65536 {
			sampleSize = 65536
		}
	}

	sample := data[:sampleSize]
	result, err := c.Compress(sample)
	if err != nil {
		return c.estimateRatio
	}

	if result.Ratio < MinCompressRatio {
		return MinCompressRatio
	}
	if result.Ratio > 1.0 {
		return 1.0
	}

	ratio := result.Ratio
	c.estimateRatio = ratio
	return ratio
}

func (c *Compressor) CompressString(s string) (*CompressResult, error) {
	return c.Compress([]byte(s))
}

func (c *Compressor) DecompressToString(compressedData []byte) (string, error) {
	result, err := c.Decompress(compressedData)
	if err != nil {
		return "", err
	}
	return string(result.Data), nil
}

func CompressWithLevel(data []byte, level int) ([]byte, error) {
	c, err := NewWithLevel(level)
	if err != nil {
		return nil, err
	}
	result, err := c.Compress(data)
	if err != nil {
		return nil, err
	}
	return result.Data, nil
}

func DecompressData(compressedData []byte) ([]byte, error) {
	c := New()
	result, err := c.Decompress(compressedData)
	if err != nil {
		return nil, err
	}
	return result.Data, nil
}

func IsCompressed(data []byte) bool {
	if len(data) < 2 {
		return false
	}
	return data[0] == 0x1f && data[1] == 0x8b
}