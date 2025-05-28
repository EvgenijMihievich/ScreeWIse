package logs

import (
	"fmt"
	"log"
	"os"
	"time"
)

// LogLevel уровень логирования
type LogLevel int

const (
	// DEBUG отладочная информация
	DEBUG LogLevel = iota
	// INFO информационные сообщения
	INFO
	// WARN предупреждения
	WARN
	// ERROR ошибки
	ERROR
	// FATAL критические ошибки
	FATAL
)

// String возвращает строковое представление уровня
func (l LogLevel) String() string {
	switch l {
	case DEBUG:
		return "DEBUG"
	case INFO:
		return "INFO"
	case WARN:
		return "WARN"
	case ERROR:
		return "ERROR"
	case FATAL:
		return "FATAL"
	default:
		return "UNKNOWN"
	}
}

// Logger структура логгера (только консольный вывод)
type Logger struct {
	level    LogLevel
	infoLog  *log.Logger
	errorLog *log.Logger
	debugLog *log.Logger
}

// NewLogger создает новый консольный логгер
func NewLogger(level LogLevel) *Logger {
	logger := &Logger{
		level: level,
	}

	// Создаем логгеры только для консольного вывода
	logger.infoLog = log.New(os.Stdout, "INFO: ", log.Ldate|log.Ltime|log.Lshortfile)
	logger.errorLog = log.New(os.Stderr, "ERROR: ", log.Ldate|log.Ltime|log.Lshortfile)
	logger.debugLog = log.New(os.Stdout, "DEBUG: ", log.Ldate|log.Ltime|log.Lshortfile)

	return logger
}

// Debug записывает отладочное сообщение
func (l *Logger) Debug(format string, v ...interface{}) {
	if l.level <= DEBUG {
		msg := fmt.Sprintf(format, v...)
		l.debugLog.Printf("🔍 %s", msg)
	}
}

// Info записывает информационное сообщение
func (l *Logger) Info(format string, v ...interface{}) {
	if l.level <= INFO {
		msg := fmt.Sprintf(format, v...)
		l.infoLog.Printf("ℹ️ %s", msg)
	}
}

// Warn записывает предупреждение
func (l *Logger) Warn(format string, v ...interface{}) {
	if l.level <= WARN {
		msg := fmt.Sprintf(format, v...)
		l.infoLog.Printf("⚠️ %s", msg)
	}
}

// Error записывает ошибку
func (l *Logger) Error(format string, v ...interface{}) {
	if l.level <= ERROR {
		msg := fmt.Sprintf(format, v...)
		l.errorLog.Printf("❌ %s", msg)
	}
}

// Fatal записывает критическую ошибку и завершает программу
func (l *Logger) Fatal(format string, v ...interface{}) {
	msg := fmt.Sprintf(format, v...)
	l.errorLog.Printf("💀 FATAL: %s", msg)
	os.Exit(1)
}

// LogEvent записывает событие с дополнительными данными
func (l *Logger) LogEvent(level LogLevel, event string, data map[string]interface{}) {
	if l.level > level {
		return
	}

	msg := fmt.Sprintf("EVENT: %s", event)
	if len(data) > 0 {
		msg += " | Data: "
		for k, v := range data {
			msg += fmt.Sprintf("%s=%v ", k, v)
		}
	}

	switch level {
	case DEBUG:
		l.Debug(msg)
	case INFO:
		l.Info(msg)
	case WARN:
		l.Warn(msg)
	case ERROR:
		l.Error(msg)
	case FATAL:
		l.Fatal(msg)
	}
}

// LogPerformance записывает метрики производительности
func (l *Logger) LogPerformance(operation string, duration time.Duration, success bool) {
	status := "✅ SUCCESS"
	if !success {
		status = "❌ FAILED"
	}

	l.Info("PERFORMANCE: %s | Duration: %v | Status: %s", operation, duration, status)
}

// LogAPICall записывает информацию о вызове API
func (l *Logger) LogAPICall(service, method string, duration time.Duration, statusCode int, err error) {
	status := fmt.Sprintf("Status: %d", statusCode)
	if err != nil {
		status += fmt.Sprintf(" | Error: %v", err)
		l.Error("API_CALL: %s.%s | Duration: %v | %s", service, method, duration, status)
	} else {
		l.Info("API_CALL: %s.%s | Duration: %v | %s", service, method, duration, status)
	}
}

// LogScreenshot записывает информацию о скриншоте
func (l *Logger) LogScreenshot(id, filename string, size int64, success bool) {
	if success {
		l.Info("SCREENSHOT: %s | File: %s | Size: %d bytes | ✅ Success", id, filename, size)
	} else {
		l.Error("SCREENSHOT: %s | File: %s | ❌ Failed", id, filename)
	}
}

// LogWindowOperation записывает операции с окном
func (l *Logger) LogWindowOperation(operation string, hwnd uintptr, success bool, details string) {
	status := "✅ Success"
	if !success {
		status = "❌ Failed"
	}

	l.Info("WINDOW_OP: %s | HWND: %v | %s | %s", operation, hwnd, status, details)
}

// Close закрывает логгер (теперь ничего не делает)
func (l *Logger) Close() error {
	return nil
}

// SetLevel устанавливает уровень логирования
func (l *Logger) SetLevel(level LogLevel) {
	l.level = level
}

// GetLevel возвращает текущий уровень логирования
func (l *Logger) GetLevel() LogLevel {
	return l.level
}

// GlobalLogger глобальный экземпляр логгера
var GlobalLogger *Logger

// InitGlobalLogger инициализирует глобальный логгер
func InitGlobalLogger(level LogLevel) error {
	GlobalLogger = NewLogger(level)
	return nil
}

// Функции для удобного использования глобального логгера
func Debug(format string, v ...interface{}) {
	if GlobalLogger != nil {
		GlobalLogger.Debug(format, v...)
	}
}

func Info(format string, v ...interface{}) {
	if GlobalLogger != nil {
		GlobalLogger.Info(format, v...)
	}
}

func Warn(format string, v ...interface{}) {
	if GlobalLogger != nil {
		GlobalLogger.Warn(format, v...)
	}
}

func Error(format string, v ...interface{}) {
	if GlobalLogger != nil {
		GlobalLogger.Error(format, v...)
	}
}

func Fatal(format string, v ...interface{}) {
	if GlobalLogger != nil {
		GlobalLogger.Fatal(format, v...)
	}
}
