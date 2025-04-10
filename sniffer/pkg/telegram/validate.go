package telegram

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

func isValidBotAPIKey(token string) (bool, error) {
	// Trim whitespace and check for empty string
	token = strings.TrimSpace(token)
	if token == "" {
		return false, fmt.Errorf("token cannot be empty")
	}

	// Construct the API URL
	url := fmt.Sprintf("https://api.telegram.org/bot%s/getMe", token)

	// Make the HTTP request
	resp, err := http.Get(url)
	if err != nil {
		return false, fmt.Errorf("failed to make request: %v", err)
	}
	defer resp.Body.Close()

	// Read the response body
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, fmt.Errorf("failed to read response: %v", err)
	}

	// Define a struct for the Telegram response
	type TelegramResponse struct {
		Ok          bool   `json:"ok"`
		Description string `json:"description,omitempty"`
	}

	// Parse the JSON response
	var result TelegramResponse
	if err := json.Unmarshal(body, &result); err != nil {
		return false, fmt.Errorf("failed to parse response: %v", err)
	}

	// Check if the request was successful
	if !result.Ok {
		return false, fmt.Errorf("invalid token: %s", result.Description)
	}

	return true, nil
}
