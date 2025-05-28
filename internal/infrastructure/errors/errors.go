package errors

import (
	"fmt"
	"runtime"
	"time"
)

// ErrorType тип ошибки
type ErrorType int

const (
	// ErrTypeGeneral общая ошибка
	ErrTypeGeneral ErrorType = iota
	// ErrTypeValidation ошибка валидации
	ErrTypeValidation
	// ErrTypeNotFound ресурс не найден
	ErrTypeNotFound
	// ErrTypePermission недостаточно прав
	ErrTypePermission
	// ErrTypeNetwork сетевая ошибка
	ErrTypeNetwork
	// ErrTypeAPI ошибка API
	ErrTypeAPI
	// ErrTypeFileSystem ошибка файловой системы
	ErrTypeFileSystem
	// ErrTypeWindowsAPI ошибка Windows API
	ErrTypeWindowsAPI
	// ErrTypeScreenshot ошибка захвата экрана
	ErrTypeScreenshot
	// ErrTypeGigaChat ошибка GigaChat API
	ErrTypeGigaChat
)

// String возвращает строковое представление типа ошибки
func (e ErrorType) String() string {
	switch e {
	case ErrTypeGeneral:
		return "GENERAL"
	case ErrTypeValidation:
		return "VALIDATION"
	case ErrTypeNotFound:
		return "NOT_FOUND"
	case ErrTypePermission:
		return "PERMISSION"
	case ErrTypeNetwork:
		return "NETWORK"
	case ErrTypeAPI:
		return "API"
	case ErrTypeFileSystem:
		return "FILESYSTEM"
	case ErrTypeWindowsAPI:
		return "WINDOWS_API"
	case ErrTypeScreenshot:
		return "SCREENSHOT"
	case ErrTypeGigaChat:
		return "GIGACHAT"
	default:
		return "UNKNOWN"
	}
}

// AppError кастомная ошибка приложения
type AppError struct {
	Type      ErrorType              `json:"type"`
	Message   string                 `json:"message"`
	Code      string                 `json:"code"`
	Details   map[string]interface{} `json:"details,omitempty"`
	Timestamp time.Time              `json:"timestamp"`
	File      string                 `json:"file"`
	Line      int                    `json:"line"`
	Function  string                 `json:"function"`
	Cause     error                  `json:"cause,omitempty"`
}

// Error реализует интерфейс error
func (e *AppError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("[%s] %s: %s (caused by: %v)", e.Type.String(), e.Code, e.Message, e.Cause)
	}
	return fmt.Sprintf("[%s] %s: %s", e.Type.String(), e.Code, e.Message)
}

// Unwrap возвращает причину ошибки
func (e *AppError) Unwrap() error {
	return e.Cause
}

// NewAppError создает новую ошибку приложения
func NewAppError(errType ErrorType, code, message string) *AppError {
	pc, file, line, _ := runtime.Caller(1)
	function := runtime.FuncForPC(pc).Name()

	return &AppError{
		Type:      errType,
		Message:   message,
		Code:      code,
		Details:   make(map[string]interface{}),
		Timestamp: time.Now(),
		File:      file,
		Line:      line,
		Function:  function,
	}
}

// NewAppErrorf создает новую ошибку приложения с форматированным сообщением
func NewAppErrorf(errType ErrorType, code, format string, args ...interface{}) *AppError {
	return NewAppError(errType, code, fmt.Sprintf(format, args...))
}

// WrapError оборачивает существующую ошибку
func WrapError(err error, errType ErrorType, code, message string) *AppError {
	pc, file, line, _ := runtime.Caller(1)
	function := runtime.FuncForPC(pc).Name()

	return &AppError{
		Type:      errType,
		Message:   message,
		Code:      code,
		Details:   make(map[string]interface{}),
		Timestamp: time.Now(),
		File:      file,
		Line:      line,
		Function:  function,
		Cause:     err,
	}
}

// WrapErrorf оборачивает существующую ошибку с форматированным сообщением
func WrapErrorf(err error, errType ErrorType, code, format string, args ...interface{}) *AppError {
	return WrapError(err, errType, code, fmt.Sprintf(format, args...))
}

// WithDetail добавляет дополнительную информацию к ошибке
func (e *AppError) WithDetail(key string, value interface{}) *AppError {
	e.Details[key] = value
	return e
}

// WithDetails добавляет несколько деталей к ошибке
func (e *AppError) WithDetails(details map[string]interface{}) *AppError {
	for k, v := range details {
		e.Details[k] = v
	}
	return e
}

// IsType проверяет тип ошибки
func (e *AppError) IsType(errType ErrorType) bool {
	return e.Type == errType
}

// IsCode проверяет код ошибки
func (e *AppError) IsCode(code string) bool {
	return e.Code == code
}

// Предопределенные коды ошибок
const (
	// Общие ошибки
	ErrCodeUnknown       = "UNKNOWN"
	ErrCodeInvalidInput  = "INVALID_INPUT"
	ErrCodeInvalidConfig = "INVALID_CONFIG"

	// Ошибки валидации
	ErrCodeValidationFailed = "VALIDATION_FAILED"
	ErrCodeMissingField     = "MISSING_FIELD"
	ErrCodeInvalidFormat    = "INVALID_FORMAT"

	// Ошибки файловой системы
	ErrCodeFileNotFound   = "FILE_NOT_FOUND"
	ErrCodeFileReadError  = "FILE_READ_ERROR"
	ErrCodeFileWriteError = "FILE_WRITE_ERROR"
	ErrCodeDirCreateError = "DIR_CREATE_ERROR"

	// Ошибки Windows API
	ErrCodeWindowNotFound     = "WINDOW_NOT_FOUND"
	ErrCodeWindowAPIFailed    = "WINDOWS_API_FAILED"
	ErrCodeTransparencyFailed = "TRANSPARENCY_FAILED"

	// Ошибки скриншота
	ErrCodeScreenshotFailed = "SCREENSHOT_FAILED"
	ErrCodeScreenshotSave   = "SCREENSHOT_SAVE_ERROR"

	// Ошибки сети и API
	ErrCodeNetworkTimeout = "NETWORK_TIMEOUT"
	ErrCodeAPIKeyInvalid  = "API_KEY_INVALID"
	ErrCodeAPIRateLimit   = "API_RATE_LIMIT"
	ErrCodeAPIServerError = "API_SERVER_ERROR"

	// Ошибки GigaChat
	ErrCodeGigaChatAuth     = "GIGACHAT_AUTH_FAILED"
	ErrCodeGigaChatUpload   = "GIGACHAT_UPLOAD_FAILED"
	ErrCodeGigaChatAnalysis = "GIGACHAT_ANALYSIS_FAILED"
)

// Фабричные функции для создания типичных ошибок

// NewValidationError создает ошибку валидации
func NewValidationError(field, reason string) *AppError {
	return NewAppErrorf(ErrTypeValidation, ErrCodeValidationFailed,
		"валидация поля '%s' провалена: %s", field, reason).
		WithDetail("field", field).
		WithDetail("reason", reason)
}

// NewFileNotFoundError создает ошибку "файл не найден"
func NewFileNotFoundError(filepath string) *AppError {
	return NewAppErrorf(ErrTypeFileSystem, ErrCodeFileNotFound,
		"файл не найден: %s", filepath).
		WithDetail("filepath", filepath)
}

// NewWindowNotFoundError создает ошибку "окно не найдено"
func NewWindowNotFoundError(title string) *AppError {
	return NewAppErrorf(ErrTypeWindowsAPI, ErrCodeWindowNotFound,
		"окно с заголовком '%s' не найдено", title).
		WithDetail("window_title", title)
}

// NewScreenshotError создает ошибку захвата экрана
func NewScreenshotError(reason string) *AppError {
	return NewAppErrorf(ErrTypeScreenshot, ErrCodeScreenshotFailed,
		"ошибка захвата экрана: %s", reason).
		WithDetail("reason", reason)
}

// NewGigaChatError создает ошибку GigaChat API
func NewGigaChatError(operation, reason string) *AppError {
	return NewAppErrorf(ErrTypeGigaChat, ErrCodeGigaChatAnalysis,
		"ошибка GigaChat API при %s: %s", operation, reason).
		WithDetail("operation", operation).
		WithDetail("reason", reason)
}

// NewNetworkError создает сетевую ошибку
func NewNetworkError(url string, err error) *AppError {
	return WrapErrorf(err, ErrTypeNetwork, ErrCodeNetworkTimeout,
		"сетевая ошибка при обращении к %s", url).
		WithDetail("url", url)
}

// NewAPIError создает ошибку API с кодом статуса
func NewAPIError(service string, statusCode int, message string) *AppError {
	code := ErrCodeAPIServerError
	if statusCode == 401 {
		code = ErrCodeAPIKeyInvalid
	} else if statusCode == 429 {
		code = ErrCodeAPIRateLimit
	}

	return NewAppErrorf(ErrTypeAPI, code,
		"ошибка API %s (код %d): %s", service, statusCode, message).
		WithDetail("service", service).
		WithDetail("status_code", statusCode)
}

// NewFileSystemError создает ошибку файловой системы
func NewFileSystemError(operation, filepath string, err error) *AppError {
	code := ErrCodeFileReadError
	if operation == "write" {
		code = ErrCodeFileWriteError
	} else if operation == "create_dir" {
		code = ErrCodeDirCreateError
	}

	return WrapErrorf(err, ErrTypeFileSystem, code,
		"ошибка файловой системы при %s: %s", operation, filepath).
		WithDetail("operation", operation).
		WithDetail("filepath", filepath)
}

// IsAppError проверяет, является ли ошибка AppError
func IsAppError(err error) bool {
	_, ok := err.(*AppError)
	return ok
}

// AsAppError преобразует ошибку в AppError или создает новую
func AsAppError(err error) *AppError {
	if appErr, ok := err.(*AppError); ok {
		return appErr
	}
	return WrapError(err, ErrTypeGeneral, ErrCodeUnknown, "неизвестная ошибка")
}

// GetErrorType извлекает тип ошибки
func GetErrorType(err error) ErrorType {
	if appErr, ok := err.(*AppError); ok {
		return appErr.Type
	}
	return ErrTypeGeneral
}

// GetErrorCode извлекает код ошибки
func GetErrorCode(err error) string {
	if appErr, ok := err.(*AppError); ok {
		return appErr.Code
	}
	return ErrCodeUnknown
}

// HasErrorCode проверяет код ошибки
func HasErrorCode(err error, code string) bool {
	if appErr, ok := err.(*AppError); ok {
		return appErr.Code == code
	}
	return false
}

// HasErrorType проверяет тип ошибки
func HasErrorType(err error, errType ErrorType) bool {
	if appErr, ok := err.(*AppError); ok {
		return appErr.Type == errType
	}
	return false
}

// ErrorSummary создает краткое описание ошибки для логирования
func ErrorSummary(err error) string {
	if appErr, ok := err.(*AppError); ok {
		return fmt.Sprintf("[%s:%s] %s", appErr.Type.String(), appErr.Code, appErr.Message)
	}
	return fmt.Sprintf("[UNKNOWN] %s", err.Error())
}
