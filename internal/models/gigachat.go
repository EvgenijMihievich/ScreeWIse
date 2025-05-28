package models

import "time"

// TokenRequest структура запроса токена для GigaChat API
type TokenRequest struct {
	Scope string `json:"scope"`
}

// TokenResponse структура ответа с токеном от GigaChat API
type TokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresAt   int64  `json:"expires_at"`
}

// FileUploadResponse структура ответа при загрузке файла
type FileUploadResponse struct {
	ID       string `json:"id"`
	Object   string `json:"object"`
	Bytes    int    `json:"bytes"`
	Created  int64  `json:"created_at"`
	Filename string `json:"filename"`
	Purpose  string `json:"purpose"`
}

// ChatMessage структура для сообщений в чате с поддержкой файлов
type ChatMessage struct {
	Role        string   `json:"role"`
	Content     string   `json:"content"`
	Attachments []string `json:"attachments,omitempty"`
}

// ChatRequest структура запроса к чату GigaChat
type ChatRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

// ChatChoice структура выбора в ответе от чата
type ChatChoice struct {
	Message      ChatMessage `json:"message"`
	Index        int         `json:"index"`
	FinishReason string      `json:"finish_reason"`
}

// ChatResponse структура ответа от чата GigaChat
type ChatResponse struct {
	Choices []ChatChoice `json:"choices"`
	Created int64        `json:"created"`
	Model   string       `json:"model"`
	Object  string       `json:"object"`
}

// GigaChatToken представляет токен доступа к GigaChat API
type GigaChatToken struct {
	Value     string    `json:"value"`
	ExpiresAt time.Time `json:"expires_at"`
	IssuedAt  time.Time `json:"issued_at"`
}

// IsValid проверяет действительность токена
func (t *GigaChatToken) IsValid() bool {
	if t.Value == "" {
		return false
	}
	// Проверяем с запасом в 5 минут
	return time.Now().Add(5 * time.Minute).Before(t.ExpiresAt)
}

// IsExpiring проверяет, истекает ли токен в ближайшее время (в течение часа)
func (t *GigaChatToken) IsExpiring() bool {
	if !t.IsValid() {
		return true
	}
	return time.Now().Add(time.Hour).After(t.ExpiresAt)
}

// UploadFile структура для загрузки файла
type UploadFile struct {
	Data     []byte `json:"-"`
	Filename string `json:"filename"`
	MimeType string `json:"mime_type"`
	Purpose  string `json:"purpose"`
}

// NewUploadFile создает новый объект загружаемого файла
func NewUploadFile(data []byte, filename, mimeType string) *UploadFile {
	return &UploadFile{
		Data:     data,
		Filename: filename,
		MimeType: mimeType,
		Purpose:  "general",
	}
}

// ImageAnalysisRequest структура запроса анализа изображения
type ImageAnalysisRequest struct {
	FileID      string `json:"file_id"`
	Prompt      string `json:"prompt"`
	Model       string `json:"model"`
	ImageWidth  int    `json:"image_width"`
	ImageHeight int    `json:"image_height"`
}

// ImageAnalysisResponse структура ответа анализа изображения
type ImageAnalysisResponse struct {
	Analysis    string        `json:"analysis"`
	Model       string        `json:"model"`
	ProcessTime time.Duration `json:"process_time"`
	Timestamp   time.Time     `json:"timestamp"`
}

// APIError структура ошибки API
type APIError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Details string `json:"details,omitempty"`
}

// Error реализует интерфейс error
func (e *APIError) Error() string {
	if e.Details != "" {
		return e.Message + ": " + e.Details
	}
	return e.Message
}

// NewAPIError создает новую ошибку API
func NewAPIError(code int, message, details string) *APIError {
	return &APIError{
		Code:    code,
		Message: message,
		Details: details,
	}
}
