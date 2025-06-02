package config

import (
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

// Config содержит конфигурацию приложения
type Config struct {
	// Настройки окна
	Window WindowConfig `json:"window"`

	// Настройки GigaChat API
	GigaChat GigaChatConfig `json:"gigachat"`

	// Настройки файлов
	Files FilesConfig `json:"files"`
}

// WindowConfig настройки прозрачного окна
type WindowConfig struct {
	Width        int32  `json:"width"`        // Ширина окна
	Height       int32  `json:"height"`       // Высота окна
	InitialX     int32  `json:"initial_x"`    // Начальная позиция X
	InitialY     int32  `json:"initial_y"`    // Начальная позиция Y
	Transparency uint8  `json:"transparency"` // Прозрачность (0-255)
	Title        string `json:"title"`        // Заголовок окна
}

// GigaChatConfig настройки GigaChat API
type GigaChatConfig struct {
	TokenURL        string        `json:"token_url"`
	BaseURL         string        `json:"base_url"`
	FilesURL        string        `json:"files_url"`
	ClientID        string        `json:"client_id"`
	Scope           string        `json:"scope"`
	AuthKey         string        `json:"auth_key"`
	Model           string        `json:"model"`
	TokenTimeout    time.Duration `json:"token_timeout"`    // Таймаут для получения токена
	UploadTimeout   time.Duration `json:"upload_timeout"`   // Таймаут для загрузки файлов
	AnalysisTimeout time.Duration `json:"analysis_timeout"` // Таймаут для анализа изображений
	MaxRetries      int           `json:"max_retries"`      // Максимальное количество попыток
	RetryDelay      time.Duration `json:"retry_delay"`      // Базовая задержка между попытками
	RetryMultiplier float64       `json:"retry_multiplier"` // Множитель для экспоненциальной задержки
}

// FilesConfig настройки работы с файлами
type FilesConfig struct {
	ScreenshotDir string `json:"screenshot_dir"` // Папка для скриншотов
	AnalysisDir   string `json:"analysis_dir"`   // Папка для анализов
}

// HotKeysConfig настройки горячих клавиш
type HotKeysConfig struct {
	ToggleClickThrough []int `json:"toggle_click_through"` // Комбинация клавиш для переключения click-through
}

// getEnv получает переменную окружения с значением по умолчанию
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// getEnvInt получает переменную окружения как int32
func getEnvInt(key string, defaultValue int32) int32 {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.ParseInt(value, 10, 32); err == nil {
			return int32(intValue)
		}
	}
	return defaultValue
}

// getEnvUint8 получает переменную окружения как uint8
func getEnvUint8(key string, defaultValue uint8) uint8 {
	if value := os.Getenv(key); value != "" {
		if intValue, err := strconv.ParseUint(value, 10, 8); err == nil {
			return uint8(intValue)
		}
	}
	return defaultValue
}

// getEnvDuration получает переменную окружения как time.Duration
func getEnvDuration(key string, defaultValue time.Duration) time.Duration {
	if value := os.Getenv(key); value != "" {
		if duration, err := time.ParseDuration(value); err == nil {
			return duration
		}
	}
	return defaultValue
}

// getEnvFloat64 получает переменную окружения как float64
func getEnvFloat64(key string, defaultValue float64) float64 {
	if value := os.Getenv(key); value != "" {
		if floatValue, err := strconv.ParseFloat(value, 64); err == nil {
			return floatValue
		}
	}
	return defaultValue
}

// NewDefaultConfig возвращает конфигурацию по умолчанию
func NewDefaultConfig() *Config {
	return &Config{
		Window: WindowConfig{
			Width:        getEnvInt("WINDOW_WIDTH", 600),
			Height:       getEnvInt("WINDOW_HEIGHT", 400),
			InitialX:     getEnvInt("WINDOW_INITIAL_X", 100),
			InitialY:     getEnvInt("WINDOW_INITIAL_Y", 100),
			Transparency: getEnvUint8("WINDOW_TRANSPARENCY", 30),
			Title:        getEnv("WINDOW_TITLE", "Transparent Overlay"),
		},
		GigaChat: GigaChatConfig{
			TokenURL:        getEnv("GIGACHAT_TOKEN_URL", "https://ngw.devices.sberbank.ru:9443/api/v2/oauth"),
			BaseURL:         getEnv("GIGACHAT_BASE_URL", "https://gigachat.devices.sberbank.ru/api/v1"),
			FilesURL:        getEnv("GIGACHAT_FILES_URL", "https://gigachat.devices.sberbank.ru/api/v1/files"),
			ClientID:        getEnv("GIGACHAT_CLIENT_ID", "9c9bf947-49ef-478f-bbf9-fce06e59e87e"),
			Scope:           getEnv("GIGACHAT_SCOPE", "GIGACHAT_API_PERS"),
			AuthKey:         getEnv("GIGACHAT_AUTH_KEY", "OWM5YmY5NDctNDllZi00NzhmLWJiZjktZmNlMDZlNTllODdlOjQ5M2UwZGFkLTU4MTctNDY2Yy1hODlkLTIwMDY3NzYwMGExZQ=="),
			Model:           getEnv("GIGACHAT_MODEL", "GigaChat-Pro"),
			TokenTimeout:    getEnvDuration("GIGACHAT_TOKEN_TIMEOUT", 15*time.Second),
			UploadTimeout:   getEnvDuration("GIGACHAT_UPLOAD_TIMEOUT", 30*time.Second),
			AnalysisTimeout: getEnvDuration("GIGACHAT_ANALYSIS_TIMEOUT", 60*time.Second),
			MaxRetries:      int(getEnvInt("GIGACHAT_MAX_RETRIES", 3)),
			RetryDelay:      getEnvDuration("GIGACHAT_RETRY_DELAY", 1*time.Second),
			RetryMultiplier: getEnvFloat64("GIGACHAT_RETRY_MULTIPLIER", 2.0),
		},
		Files: FilesConfig{
			ScreenshotDir: getEnv("FILES_SCREENSHOT_DIR", "screenshots"),
			AnalysisDir:   getEnv("FILES_ANALYSIS_DIR", "analysis"),
		},
	}
}

// Load загружает конфигурацию из переменных окружения
func Load() *Config {
	// Пытаемся загрузить .env файл (не критично если не найден)
	_ = godotenv.Load(".env")

	return NewDefaultConfig()
}
