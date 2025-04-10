package util

import (
	"bytes"
	"fmt"
	"io"
	"mime/multipart"
	"os"
)

func ReadToMultiPart(filepath string) ([]byte, string, error) {
	// Open the file
	file, err := os.Open(filepath)
	if err != nil {
		return nil, "", fmt.Errorf("failed to open file: %v", err)
	}
	defer file.Close()

	// Create a buffer for the multipart form data
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)

	// Add the file as a form field named "file" (Vikunja expects this)
	part, err := writer.CreateFormFile("file", filepath) // Use original filename
	if err != nil {
		return nil, "", fmt.Errorf("failed to create form file: %v", err)
	}
	_, err = io.Copy(part, file)
	if err != nil {
		return nil, "", fmt.Errorf("failed to copy file content: %v", err)
	}

	// Close the writer to finalize the multipart form
	err = writer.Close()
	if err != nil {
		return nil, "", fmt.Errorf("failed to close writer: %v", err)
	}

	// Return the bytes and content type
	return body.Bytes(), writer.FormDataContentType(), nil
}
