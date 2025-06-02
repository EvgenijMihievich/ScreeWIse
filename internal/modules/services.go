package modules

import (
	"fmt"
	"image"
	"log"
	"os"
	"path/filepath"

	"testtask/config"
	"testtask/internal/infrastructure/service"
	"testtask/internal/models"
	"testtask/internal/provider"
)

// ScreenshotService сервис для работы со скриншотами
type ScreenshotService struct {
	screenshotService *service.ScreenshotService
}

// NewScreenshotService создает новый сервис скриншотов
func NewScreenshotService(cfg *config.Config) *ScreenshotService {
	return &ScreenshotService{
		screenshotService: service.NewScreenshotService(cfg),
	}
}

// CaptureAndSave захватывает область экрана и сохраняет скриншот
func (s *ScreenshotService) CaptureAndSave(x, y, width, height int32) (*models.Screenshot, error) {
	return s.screenshotService.CaptureArea(x, y, width, height)
}

// AnalysisService сервис для работы с анализами изображений
type AnalysisService struct {
	config         *config.Config
	gigachatClient *provider.GigaChatClient
}

// NewAnalysisService создает новый сервис анализов
func NewAnalysisService(cfg *config.Config) *AnalysisService {
	return &AnalysisService{
		config:         cfg,
		gigachatClient: provider.NewGigaChatClient(&cfg.GigaChat),
	}
}

// AnalyzeAndSave анализирует изображение и сохраняет результат в файл
func (s *AnalysisService) AnalyzeAndSave(img image.Image, screenshotID string) (*models.Analysis, error) {
	log.Println("🤖 Начинаем анализ изображения в GigaChat...")

	// Отправляем изображение на анализ
	analysisText, err := s.gigachatClient.AnalyzeImage(img)
	if err != nil {
		return nil, fmt.Errorf("ошибка анализа изображения: %v", err)
	}

	// Создаем объект анализа
	analysis := models.NewAnalysis(screenshotID, analysisText, s.config.GigaChat.Model)

	// Сохраняем анализ в файл
	if err := s.saveAnalysisToFile(analysis); err != nil {
		log.Printf("⚠️ Ошибка сохранения анализа в файл: %v", err)
		// Не прерываем выполнение, возвращаем анализ
	}

	log.Printf("✅ Анализ изображения завершен: %d символов", len(analysisText))
	return analysis, nil
}

// saveAnalysisToFile сохраняет результат анализа в текстовый файл
func (s *AnalysisService) saveAnalysisToFile(analysis *models.Analysis) error {
	// Создаем содержимое файла
	content := fmt.Sprintf("=== АНАЛИЗ ИЗОБРАЖЕНИЯ ОТ GIGACHAT ===\n"+
		"ID анализа: %s\n"+
		"ID скриншота: %s\n"+
		"Модель: %s\n"+
		"Время: %s\n\n"+
		"%s",
		analysis.ID,
		analysis.ScreenshotID,
		analysis.Model,
		analysis.Timestamp.Format("2006-01-02 15:04:05"),
		analysis.Content)

	// Создаем папку для анализов, если её нет
	analysisDir := s.config.Files.AnalysisDir
	if err := os.MkdirAll(analysisDir, 0755); err != nil {
		return fmt.Errorf("не удалось создать папку для анализов: %v", err)
	}

	// Создаем имя файла
	filename := fmt.Sprintf("analysis_%s.txt", analysis.ID)
	filepath := filepath.Join(analysisDir, filename)

	// Создаем файл
	file, err := os.Create(filepath)
	if err != nil {
		return fmt.Errorf("не удалось создать файл: %v", err)
	}
	defer file.Close()

	// Записываем содержимое в файл
	if _, err := file.WriteString(content); err != nil {
		return fmt.Errorf("не удалось записать анализ: %v", err)
	}

	// Обновляем путь к файлу в модели
	analysis.FilePath = filepath

	log.Printf("📄 Анализ сохранен в файл: %s", filepath)
	return nil
}
