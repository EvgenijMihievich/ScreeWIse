package provider

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"testtask/config"
	"testtask/internal/models"
)

// getEnv получает переменную окружения с значением по умолчанию
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// GigaChatClient клиент для работы с GigaChat API
type GigaChatClient struct {
	httpClient   *http.Client
	config       *config.GigaChatConfig
	accessToken  string
	tokenExpires int64
	mutex        sync.Mutex
}

// NewGigaChatClient создает новый клиент для GigaChat API
func NewGigaChatClient(cfg *config.GigaChatConfig) *GigaChatClient {
	// Создаем HTTP клиент с настройкой для работы с российскими сертификатами
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // Игнорируем проверку сертификатов для GigaChat API
		},
	}

	return &GigaChatClient{
		config: cfg,
		httpClient: &http.Client{
			Timeout:   cfg.RequestTimeout,
			Transport: tr,
		},
	}
}

// GetAccessToken получает токен доступа для GigaChat API
func (gc *GigaChatClient) GetAccessToken() error {
	gc.mutex.Lock()
	defer gc.mutex.Unlock()

	// Проверяем, не истек ли текущий токен
	if gc.accessToken != "" && time.Now().Unix() < gc.tokenExpires-60 {
		return nil // Токен еще действителен
	}

	log.Println("🔑 Получаем новый токен доступа для GigaChat...")

	// Подготавливаем данные для запроса в формате form-urlencoded
	data := fmt.Sprintf("scope=%s", gc.config.Scope)

	log.Printf("📤 Отправляем запрос токена: %s", data)

	// Создаем HTTP запрос
	req, err := http.NewRequest("POST", gc.config.TokenURL, strings.NewReader(data))
	if err != nil {
		log.Printf("❌ Ошибка создания запроса: %v", err)
		return fmt.Errorf("ошибка создания запроса: %v", err)
	}

	// Устанавливаем заголовки
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("RqUID", generateUUID4())
	req.Header.Set("Authorization", "Basic "+gc.config.AuthKey)

	log.Printf("🌐 URL: %s", req.URL.String())
	log.Printf("📋 Заголовки: Content-Type=%s, Authorization=Basic %s...",
		req.Header.Get("Content-Type"), gc.config.AuthKey[:20])

	// Выполняем запрос с таймаутом
	log.Println("⏳ Отправляем запрос токена...")
	resp, err := gc.httpClient.Do(req)
	if err != nil {
		log.Printf("❌ Ошибка выполнения запроса токена: %v", err)
		return fmt.Errorf("ошибка выполнения запроса: %v", err)
	}
	defer resp.Body.Close()

	// Читаем ответ
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("❌ Ошибка чтения ответа токена: %v", err)
		return fmt.Errorf("ошибка чтения ответа: %v", err)
	}

	log.Printf("📥 Статус ответа: %d", resp.StatusCode)
	log.Printf("📥 Тело ответа: %s", string(body))

	if resp.StatusCode != http.StatusOK {
		// Детальная обработка различных ошибок
		switch resp.StatusCode {
		case 400:
			log.Printf("❌ Ошибка 400 - неверные параметры запроса")
			return models.NewAPIError(400, "неверные параметры запроса", string(body))
		case 401:
			log.Printf("❌ Ошибка 401 - неверная авторизация")
			return models.NewAPIError(401, "неверная авторизация", string(body))
		case 403:
			log.Printf("❌ Ошибка 403 - доступ запрещен")
			return models.NewAPIError(403, "доступ запрещен. Возможно, неверный ключ авторизации или scope", string(body))
		case 429:
			log.Printf("❌ Ошибка 429 - превышен лимит запросов")
			return models.NewAPIError(429, "превышен лимит запросов", string(body))
		default:
			log.Printf("❌ Ошибка %d - неизвестная ошибка", resp.StatusCode)
			return models.NewAPIError(resp.StatusCode, "неизвестная ошибка получения токена", string(body))
		}
	}

	// Парсим ответ
	var tokenResp models.TokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		log.Printf("❌ Ошибка парсинга ответа токена: %v", err)
		return fmt.Errorf("ошибка парсинга ответа токена: %v", err)
	}

	// Сохраняем токен
	gc.accessToken = tokenResp.AccessToken
	gc.tokenExpires = tokenResp.ExpiresAt

	log.Printf("✅ Токен доступа получен, действителен до: %s",
		time.Unix(tokenResp.ExpiresAt, 0).Format("2006-01-02 15:04:05"))

	return nil
}

// UploadFile загружает файл в GigaChat API
func (gc *GigaChatClient) UploadFile(fileData *models.UploadFile) (string, error) {
	log.Printf("📁 Загружаем файл в GigaChat: %s (%d байт)", fileData.Filename, len(fileData.Data))

	// Проверяем токен
	if err := gc.ensureValidToken(); err != nil {
		log.Printf("❌ Ошибка получения токена для загрузки файла: %v", err)
		return "", fmt.Errorf("ошибка получения токена: %v", err)
	}

	// Создаем multipart form data
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	// Добавляем поле purpose
	if err := writer.WriteField("purpose", fileData.Purpose); err != nil {
		return "", fmt.Errorf("ошибка добавления purpose: %v", err)
	}

	// Создаем form field для файла с правильным MIME-типом
	h := make(map[string][]string)
	h["Content-Disposition"] = []string{fmt.Sprintf(`form-data; name="file"; filename="%s"`, fileData.Filename)}
	h["Content-Type"] = []string{fileData.MimeType}

	part, err := writer.CreatePart(h)
	if err != nil {
		return "", fmt.Errorf("ошибка создания form field: %v", err)
	}

	// Записываем данные изображения
	if _, err := part.Write(fileData.Data); err != nil {
		return "", fmt.Errorf("ошибка записи данных изображения: %v", err)
	}

	// Закрываем writer
	if err := writer.Close(); err != nil {
		return "", fmt.Errorf("ошибка закрытия writer: %v", err)
	}

	// Создаем HTTP запрос
	req, err := http.NewRequest("POST", gc.config.FilesURL, &buf)
	if err != nil {
		return "", fmt.Errorf("ошибка создания запроса: %v", err)
	}

	// Устанавливаем заголовки
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+gc.accessToken)

	log.Printf("🌐 Отправляем файл на %s с MIME-типом %s", gc.config.FilesURL, fileData.MimeType)

	// Выполняем запрос
	resp, err := gc.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("ошибка выполнения запроса: %v", err)
	}
	defer resp.Body.Close()

	// Читаем ответ
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("ошибка чтения ответа: %v", err)
	}

	log.Printf("📥 Статус загрузки файла: %d", resp.StatusCode)

	if resp.StatusCode != http.StatusOK {
		log.Printf("❌ Ошибка загрузки файла: %s", string(body))
		return "", models.NewAPIError(resp.StatusCode, "ошибка загрузки файла", string(body))
	}

	// Парсим ответ
	var uploadResp models.FileUploadResponse
	if err := json.Unmarshal(body, &uploadResp); err != nil {
		return "", fmt.Errorf("ошибка парсинга ответа загрузки: %v", err)
	}

	log.Printf("✅ Файл загружен с ID: %s", uploadResp.ID)
	return uploadResp.ID, nil
}

// AnalyzeImage отправляет скриншот в GigaChat для анализа изображения
func (gc *GigaChatClient) AnalyzeImage(img image.Image) (string, error) {
	log.Println("🤖 Отправляем изображение в GigaChat для анализа...")

	// Проверяем токен
	if err := gc.ensureValidToken(); err != nil {
		log.Printf("❌ Ошибка получения токена для анализа: %v", err)
		return "", fmt.Errorf("ошибка получения токена: %v", err)
	}

	// Конвертируем изображение в PNG байты
	var imgBuffer bytes.Buffer
	if err := png.Encode(&imgBuffer, img); err != nil {
		log.Printf("❌ Ошибка кодирования изображения в PNG: %v", err)
		return "", fmt.Errorf("ошибка кодирования изображения: %v", err)
	}

	// Создаем имя файла с временной меткой
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	filename := fmt.Sprintf("screenshot_%s.png", timestamp)

	// Создаем объект для загрузки
	uploadFile := models.NewUploadFile(imgBuffer.Bytes(), filename, "image/png")

	// Загружаем файл в GigaChat
	fileID, err := gc.UploadFile(uploadFile)
	if err != nil {
		log.Printf("❌ Ошибка загрузки файла: %v", err)
		return "", fmt.Errorf("ошибка загрузки файла: %v", err)
	}

	// Получаем размеры изображения для контекста
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	// Создаем сообщение с прикрепленным изображением
	promptTemplate := getEnv("ANALYSIS_PROMPT_TEMPLATE",
		"Проанализируй это изображение размером %dx%d пикселей. "+
			"Опиши что ты видишь на изображении максимально подробно. "+
			"Определи тип контента (интерфейс приложения, веб-страница, документ, и т.д.) "+
			"и предложи возможные действия или анализ.")

	prompt := fmt.Sprintf(promptTemplate, width, height)

	chatRequest := models.ChatRequest{
		Model: gc.config.Model,
		Messages: []models.ChatMessage{
			{
				Role:    "user",
				Content: prompt,
				Attachments: []string{
					fileID,
				},
			},
		},
		Stream: false,
	}

	jsonData, err := json.Marshal(chatRequest)
	if err != nil {
		log.Printf("❌ Ошибка сериализации запроса чата: %v", err)
		return "", fmt.Errorf("ошибка сериализации запроса чата: %v", err)
	}

	// Логируем JSON для отладки (без полного содержимого, чтобы не засорять лог)
	log.Printf("📋 Отправляем запрос на анализ изображения с файлом ID: %s", fileID)

	// Создаем HTTP запрос
	req, err := http.NewRequest("POST", gc.config.BaseURL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		log.Printf("❌ Ошибка создания запроса чата: %v", err)
		return "", fmt.Errorf("ошибка создания запроса чата: %v", err)
	}

	// Устанавливаем заголовки
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+gc.accessToken)

	log.Println("🚀 Отправляем запрос на анализ изображения...")

	// Выполняем запрос
	resp, err := gc.httpClient.Do(req)
	if err != nil {
		log.Printf("❌ Ошибка выполнения запроса анализа: %v", err)
		return "", fmt.Errorf("ошибка выполнения запроса чата: %v", err)
	}
	defer resp.Body.Close()

	// Читаем ответ
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("❌ Ошибка чтения ответа анализа: %v", err)
		return "", fmt.Errorf("ошибка чтения ответа чата: %v", err)
	}

	log.Printf("📥 Статус анализа: %d", resp.StatusCode)
	if resp.StatusCode != http.StatusOK {
		log.Printf("❌ Ошибка анализа: статус %d", resp.StatusCode)
		log.Printf("📥 Ответ сервера: %s", string(body))
		return "", models.NewAPIError(resp.StatusCode, "ошибка анализа", string(body))
	}

	// Парсим ответ
	var chatResp models.ChatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		log.Printf("❌ Ошибка парсинга ответа анализа: %v", err)
		return "", fmt.Errorf("ошибка парсинга ответа чата: %v", err)
	}

	// Извлекаем ответ
	if len(chatResp.Choices) == 0 {
		log.Printf("❌ Пустой ответ от GigaChat")
		return "", fmt.Errorf("пустой ответ от GigaChat")
	}

	analysis := chatResp.Choices[0].Message.Content
	log.Printf("🎯 Анализ изображения от GigaChat получен: %d символов", len(analysis))

	return analysis, nil
}

// ensureValidToken проверяет действительность токена и обновляет его при необходимости
func (gc *GigaChatClient) ensureValidToken() error {
	log.Println("🔍 Проверяем действительность токена...")

	// Проверяем, есть ли токен и не истек ли он (с запасом в 5 минут)
	if gc.accessToken == "" || time.Now().Unix() > (gc.tokenExpires-300) {
		log.Println("🔄 Токен отсутствует или истекает, обновляем...")
		return gc.GetAccessToken()
	}

	log.Println("✅ Токен действителен")
	return nil
}

// generateUUID4 генерирует UUID версии 4 для заголовка RqUID
func generateUUID4() string {
	uuid := make([]byte, 16)
	_, err := rand.Read(uuid)
	if err != nil {
		// Fallback на время, если crypto/rand недоступен
		timestamp := time.Now().UnixNano()
		return fmt.Sprintf("%x-%x-%x-%x-%x",
			timestamp&0xffffffff,
			(timestamp>>32)&0xffff,
			((timestamp>>48)&0x0fff)|0x4000,
			((timestamp>>60)&0x3fff)|0x8000,
			timestamp&0xffffffffffff)
	}

	// Устанавливаем версию (4) и вариант согласно RFC 4122
	uuid[6] = (uuid[6] & 0x0f) | 0x40 // Версия 4
	uuid[8] = (uuid[8] & 0x3f) | 0x80 // Вариант 10

	return fmt.Sprintf("%x-%x-%x-%x-%x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}
