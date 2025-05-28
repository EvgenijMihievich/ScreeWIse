package modules

import (
	"fmt"
	"image"
	"log"

	"testtask/config"
	"testtask/internal/infrastructure/service"
	"testtask/internal/models"
	"testtask/internal/provider"
	"testtask/internal/storages"
)

// ScreenshotService сервис для работы со скриншотами
type ScreenshotService struct {
	screenshotRepo *storages.FileScreenshotRepository
	infraService   *service.ScreenshotService
}

// NewScreenshotService создает новый сервис скриншотов
func NewScreenshotService(cfg *config.Config) *ScreenshotService {
	screenshotRepo := storages.NewFileScreenshotRepository(cfg.Files.ScreenshotDir + "/metadata")
	infraService := service.NewScreenshotService(cfg)

	return &ScreenshotService{
		screenshotRepo: screenshotRepo,
		infraService:   infraService,
	}
}

// CaptureAndSave захватывает область экрана и сохраняет скриншот
func (s *ScreenshotService) CaptureAndSave(x, y, width, height int32) (*models.Screenshot, error) {
	// Захватываем скриншот
	screenshot, err := s.infraService.CaptureArea(x, y, width, height)
	if err != nil {
		return nil, fmt.Errorf("ошибка захвата скриншота: %v", err)
	}

	// Сохраняем изображение
	if err := s.infraService.SaveScreenshot(screenshot); err != nil {
		return nil, fmt.Errorf("ошибка сохранения изображения: %v", err)
	}

	// Сохраняем метаданные
	if err := s.screenshotRepo.Save(screenshot); err != nil {
		log.Printf("⚠️ Ошибка сохранения метаданных скриншота: %v", err)
		// Не прерываем выполнение, так как изображение уже сохранено
	}

	log.Printf("✅ Скриншот захвачен и сохранен: %s", screenshot.Filename)
	return screenshot, nil
}

// GetAllScreenshots получает все сохраненные скриншоты
func (s *ScreenshotService) GetAllScreenshots() ([]*models.Screenshot, error) {
	return s.screenshotRepo.GetAll()
}

// GetScreenshot получает скриншот по ID
func (s *ScreenshotService) GetScreenshot(id string) (*models.Screenshot, error) {
	return s.screenshotRepo.GetByID(id)
}

// DeleteScreenshot удаляет скриншот
func (s *ScreenshotService) DeleteScreenshot(id string) error {
	return s.screenshotRepo.Delete(id)
}

// AnalysisService сервис для работы с анализами изображений
type AnalysisService struct {
	analysisRepo   *storages.FileAnalysisRepository
	gigachatClient *provider.GigaChatClient
}

// NewAnalysisService создает новый сервис анализов
func NewAnalysisService(cfg *config.Config) *AnalysisService {
	analysisRepo := storages.NewFileAnalysisRepository(cfg.Files.AnalysisDir + "/metadata")
	gigachatClient := provider.NewGigaChatClient(&cfg.GigaChat)

	return &AnalysisService{
		analysisRepo:   analysisRepo,
		gigachatClient: gigachatClient,
	}
}

// AnalyzeImage анализирует изображение с помощью GigaChat
func (s *AnalysisService) AnalyzeImage(img image.Image, screenshotID string) (*models.Analysis, error) {
	log.Println("🤖 Начинаем анализ изображения в GigaChat...")

	// Отправляем изображение на анализ
	analysisText, err := s.gigachatClient.AnalyzeImage(img)
	if err != nil {
		return nil, fmt.Errorf("ошибка анализа изображения: %v", err)
	}

	// Создаем объект анализа
	analysis := models.NewAnalysis(screenshotID, analysisText, "GigaChat-Pro")

	// Сохраняем анализ в репозиторий
	if err := s.analysisRepo.Save(analysis); err != nil {
		log.Printf("⚠️ Ошибка сохранения метаданных анализа: %v", err)
		// Не прерываем выполнение
	}

	log.Printf("✅ Анализ изображения завершен: %d символов", len(analysisText))
	return analysis, nil
}

// GetAnalysesByScreenshot получает анализы для конкретного скриншота
func (s *AnalysisService) GetAnalysesByScreenshot(screenshotID string) ([]*models.Analysis, error) {
	return s.analysisRepo.GetByScreenshotID(screenshotID)
}

// GetAllAnalyses получает все анализы
func (s *AnalysisService) GetAllAnalyses() ([]*models.Analysis, error) {
	return s.analysisRepo.GetAll()
}

// GetAnalysis получает анализ по ID
func (s *AnalysisService) GetAnalysis(id string) (*models.Analysis, error) {
	return s.analysisRepo.GetByID(id)
}

// DeleteAnalysis удаляет анализ
func (s *AnalysisService) DeleteAnalysis(id string) error {
	return s.analysisRepo.Delete(id)
}

// StateService сервис для работы с состоянием приложения
type StateService struct {
	stateRepo  *storages.FileWindowStateRepository
	configRepo *storages.FileConfigRepository
}

// NewStateService создает новый сервис состояния
func NewStateService(stateFile, configFile string) *StateService {
	stateRepo := storages.NewFileWindowStateRepository(stateFile)
	configRepo := storages.NewFileConfigRepository(configFile)

	return &StateService{
		stateRepo:  stateRepo,
		configRepo: configRepo,
	}
}

// SaveWindowState сохраняет состояние окна
func (s *StateService) SaveWindowState(state *models.WindowState) error {
	return s.stateRepo.Save(state)
}

// LoadWindowState загружает состояние окна
func (s *StateService) LoadWindowState() (*models.WindowState, error) {
	return s.stateRepo.Load()
}

// SaveWindowConfig сохраняет конфигурацию окна
func (s *StateService) SaveWindowConfig(config *models.WindowConfig) error {
	return s.configRepo.SaveConfig(config)
}

// LoadWindowConfig загружает конфигурацию окна
func (s *StateService) LoadWindowConfig() (*models.WindowConfig, error) {
	return s.configRepo.LoadConfig()
}
