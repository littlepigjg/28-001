package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"privacy-mask/internal/model"
	"privacy-mask/pkg/fieldident"
	"privacy-mask/pkg/logger"
)

type FieldService struct {
	identifier *fieldident.FieldIdentifier
	logger     *logger.Logger
}

func NewFieldService(ident *fieldident.FieldIdentifier, log *logger.Logger) *FieldService {
	return &FieldService{
		identifier: ident,
		logger:     log,
	}
}

func (s *FieldService) DetectFields(ctx context.Context, headers []string, samples [][]string) ([]model.FieldDetectionResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	if len(headers) == 0 {
		return nil, fmt.Errorf("headers cannot be empty")
	}

	sampleData := make(map[string][]string)
	if len(samples) > 0 {
		maxSamples := len(samples)
		if maxSamples > 50 {
			maxSamples = 50
		}

		for colIdx, header := range headers {
			var colSamples []string
			for _, row := range samples {
				if colIdx < len(row) {
					colSamples = append(colSamples, row[colIdx])
				}
			}
			sampleData[header] = colSamples
		}
	}

	detectReq := &fieldident.DetectRequest{
		ColumnNames: headers,
		SampleData:  sampleData,
		Context:     ctx,
	}

	detectResult, err := s.identifier.DetectFields(detectReq)
	if err != nil {
		s.logger.Errorf("field detection failed: %v", err)
		return nil, fmt.Errorf("field detection failed: %w", err)
	}

	results := make([]model.FieldDetectionResult, 0, len(detectResult.Fields))
	for _, f := range detectResult.Fields {
		result := model.FieldDetectionResult{
			FieldName:    f.ColumnName,
			DetectedType: f.Category,
			Confidence:   f.Confidence,
			IsSensitive:  f.Sensitivity == "high" || f.Sensitivity == "medium",
			DetectedAt:   time.Now(),
		}

		maskType := mapFieldTypeToMaskType(f.Category)
		result.SuggestedMaskType = maskType
		result.SuggestedEncrypt = shouldEncryptField(f.Category)

		if f.Confidence < 0.5 {
			continue
		}

		results = append(results, result)
	}

	return results, nil
}

func (s *FieldService) AutoMapColumns(ctx context.Context, headers []string) ([]model.ColumnMapping, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	if len(headers) == 0 {
		return nil, fmt.Errorf("headers cannot be empty")
	}

	detectReq := &fieldident.DetectRequest{
		ColumnNames: headers,
		Context:     ctx,
	}

	detectResult, err := s.identifier.DetectFields(detectReq)
	if err != nil {
		s.logger.Errorf("field detection failed for auto mapping: %v", err)
		return nil, fmt.Errorf("field detection failed: %w", err)
	}

	var mappings []model.ColumnMapping
	for _, f := range detectResult.Fields {
		if f.Sensitivity == "none" || f.Category == "" {
			continue
		}

		maskType := mapFieldTypeToMaskType(f.Category)
		operationType := model.OperationMask

		if f.Category == "password" {
			operationType = model.OperationEncrypt
		}

		mapping := model.ColumnMapping{
			SourceColumn:  f.ColumnName,
			OperationType: operationType,
			MaskType:      maskType,
			Enabled:       true,
		}

		if operationType == model.OperationEncrypt {
			mapping.KeyID = fmt.Sprintf("auto-key-%s-%d", f.Category, time.Now().UnixNano())
			mapping.Algorithm = model.AlgorithmAES256GCM
		}

		mappings = append(mappings, mapping)
	}

	return mappings, nil
}

func (s *FieldService) ValidateMappings(ctx context.Context, mappings []model.ColumnMapping) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("context cancelled: %w", err)
	}

	if len(mappings) == 0 {
		return fmt.Errorf("mappings cannot be empty")
	}

	seen := make(map[string]bool)
	for i, m := range mappings {
		if m.SourceColumn == "" {
			return fmt.Errorf("mapping %d: source column cannot be empty", i)
		}

		if seen[m.SourceColumn] {
			return fmt.Errorf("mapping %d: duplicate source column %s", i, m.SourceColumn)
		}
		seen[m.SourceColumn] = true

		switch m.OperationType {
		case model.OperationMask:
			if m.MaskType == "" {
				return fmt.Errorf("mapping %d (column %s): mask type is required for mask operation", i, m.SourceColumn)
			}
			if !isValidMaskType(m.MaskType) {
				return fmt.Errorf("mapping %d (column %s): invalid mask type %s", i, m.SourceColumn, m.MaskType)
			}

		case model.OperationEncrypt:
			if m.KeyID == "" {
				return fmt.Errorf("mapping %d (column %s): key ID is required for encrypt operation", i, m.SourceColumn)
			}

		case model.OperationDecrypt:
			if m.KeyID == "" {
				return fmt.Errorf("mapping %d (column %s): key ID is required for decrypt operation", i, m.SourceColumn)
			}

		case model.OperationMask + "_custom":
			if m.MaskType == "" {
				return fmt.Errorf("mapping %d (column %s): custom mask type is required", i, m.SourceColumn)
			}

		default:
			return fmt.Errorf("mapping %d (column %s): unsupported operation type %s", i, m.SourceColumn, m.OperationType)
		}
	}

	return nil
}

func (s *FieldService) DetectColumnsWithSamples(ctx context.Context, columns []string, sampleData map[string][]string) (*fieldident.DetectResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("context cancelled: %w", err)
	}

	result, err := s.identifier.BatchDetect(ctx, columns, sampleData)
	if err != nil {
		s.logger.Errorf("batch detection failed: %v", err)
		return nil, fmt.Errorf("batch detection failed: %w", err)
	}

	return result, nil
}

func mapFieldTypeToMaskType(category string) string {
	categoryLower := strings.ToLower(category)
	maskMap := map[string]string{
		"phone":              model.MaskPhone,
		"id_card":            model.MaskIDCard,
		"email":              model.MaskEmail,
		"bank_card":          model.MaskBankCard,
		"credit_card":        model.MaskBankCard,
		"credit_card_cvv":    model.MaskBankCard,
		"credit_card_expiry": model.MaskBankCard,
		"real_name":          model.MaskName,
		"password":           model.MaskCustom,
		"address":            model.MaskAddress,
		"ssn":                model.MaskIDCard,
		"passport":           model.MaskIDCard,
		"ip_address":         model.MaskCustom,
	}

	if maskType, ok := maskMap[categoryLower]; ok {
		return maskType
	}

	return model.MaskCustom
}

func shouldEncryptField(category string) bool {
	categoryLower := strings.ToLower(category)
	encryptTypes := map[string]bool{
		"password":    true,
		"id_card":     true,
		"ssn":         true,
		"passport":    true,
		"bank_card":   true,
		"credit_card": true,
	}

	return encryptTypes[categoryLower]
}

func isValidMaskType(maskType string) bool {
	validTypes := map[string]bool{
		model.MaskPhone:    true,
		model.MaskIDCard:   true,
		model.MaskEmail:    true,
		model.MaskBankCard: true,
		model.MaskName:     true,
		model.MaskAddress:  true,
		model.MaskCustom:   true,
		"generic":          true,
	}

	return validTypes[maskType]
}