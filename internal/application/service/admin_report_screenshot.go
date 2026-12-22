package service

import (
	"bytes"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"mime/multipart"
	"net/http"

	"github.com/Doratou/Backend/internal/domain/entity"
	"github.com/Doratou/Backend/internal/domain/exception"
)

const maxReportScreenshotBytes = 5 << 20

func readReportScreenshot(header *multipart.FileHeader) (*entity.ReportScreenshot, error) {
	if header == nil {
		return nil, nil
	}
	if header.Size > maxReportScreenshotBytes {
		return nil, exception.ErrFileTooLarge
	}
	file, err := header.Open()
	if err != nil {
		return nil, exception.Wrap(exception.ErrBadRequest, err)
	}
	defer file.Close()

	content, err := io.ReadAll(io.LimitReader(file, maxReportScreenshotBytes+1))
	if err != nil {
		return nil, exception.Wrap(exception.ErrBadRequest, err)
	}
	if len(content) > maxReportScreenshotBytes {
		return nil, exception.ErrFileTooLarge
	}
	mimeType := http.DetectContentType(content)
	if mimeType != "image/jpeg" && mimeType != "image/png" {
		return nil, exception.ErrInvalidFileType
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(content)); err != nil {
		return nil, exception.ErrInvalidFileType
	}
	return &entity.ReportScreenshot{Content: content, MIMEType: mimeType, SizeBytes: int64(len(content))}, nil
}
