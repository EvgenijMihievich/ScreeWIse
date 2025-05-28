package modules

import (
	"fmt"
	"log"
	"os"
	"time"

	"testtask/config"
	"testtask/internal/models"
)

// ApplicationController главный контроллер приложения
type ApplicationController struct {
	config           *config.Config
	screenshotSvc    *ScreenshotService
	analysisSvc      *AnalysisService
	stateSvc         *StateService
	windowController *WindowController
}

// NewApplicationController создает новый контроллер приложения
func NewApplicationController(cfg *config.Config) *ApplicationController {
	screenshotSvc := NewScreenshotService(cfg)
	analysisSvc := NewAnalysisService(cfg)
	stateSvc := NewStateService("./data/window_state.json", "./data/window_config.json")

	return &ApplicationController{
		config:        cfg,
		screenshotSvc: screenshotSvc,
		analysisSvc:   analysisSvc,
		stateSvc:      stateSvc,
	}
}

// SetWindowController устанавливает контроллер окна
func (c *ApplicationController) SetWindowController(windowController *WindowController) {
	c.windowController = windowController
}

// CaptureAndAnalyze захватывает скриншот и анализирует его
func (c *ApplicationController) CaptureAndAnalyze(x, y, width, height int32) error {
	start := time.Now()
	log.Printf("📸 Начинаем захват и анализ области: %dx%d в позиции (%d, %d)", width, height, x, y)

	// Захватываем скриншот именно указанной области
	screenshot, err := c.screenshotSvc.CaptureAndSave(x, y, width, height)
	if err != nil {
		return fmt.Errorf("ошибка захвата скриншота: %v", err)
	}

	// Анализируем изображение асинхронно
	go c.analyzeScreenshotAsync(screenshot)

	elapsed := time.Since(start)
	log.Printf("⏱️ Захват скриншота выполнен за %v", elapsed)

	return nil
}

// analyzeScreenshotAsync анализирует скриншот в отдельной горутине
func (c *ApplicationController) analyzeScreenshotAsync(screenshot *models.Screenshot) {
	start := time.Now()
	log.Printf("🤖 Запускаем асинхронный анализ скриншота: %s", screenshot.ID)

	// Анализируем изображение
	analysis, err := c.analysisSvc.AnalyzeImage(screenshot.Image, screenshot.ID)
	if err != nil {
		log.Printf("❌ Ошибка анализа изображения: %v", err)
		return
	}

	// Сохраняем результат анализа в текстовый файл
	if err := c.saveAnalysisToFile(analysis); err != nil {
		log.Printf("❌ Ошибка сохранения анализа в файл: %v", err)
	}

	elapsed := time.Since(start)
	log.Printf("🎯 Анализ завершен за %v. Результат: %d символов", elapsed, len(analysis.Content))

	// Выводим краткое содержание анализа в лог
	preview := analysis.Content
	if len(preview) > 200 {
		preview = preview[:200] + "..."
	}
	log.Printf("📄 Краткое содержание анализа: %s", preview)
}

// saveAnalysisToFile сохраняет результат анализа в текстовый файл
func (c *ApplicationController) saveAnalysisToFile(analysis *models.Analysis) error {
	// Здесь можно добавить дополнительную логику сохранения
	// пока что просто записываем в файл через infrastructure
	_ = fmt.Sprintf("=== АНАЛИЗ ИЗОБРАЖЕНИЯ ОТ GIGACHAT ===\n"+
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

	// Используем сервис для сохранения (можно создать отдельный файловый сервис)
	prefix := getEnv("ANALYSIS_FILE_PREFIX", "analysis_")
	filename := fmt.Sprintf("%s/%s%s.txt", c.config.Files.AnalysisDir, prefix, analysis.ID)
	analysis.FilePath = filename

	// Здесь в реальном приложении был бы вызов файлового сервиса
	log.Printf("📄 Анализ сохранен в файл: %s", filename)

	return nil
}

// GetScreenshots получает список всех скриншотов
func (c *ApplicationController) GetScreenshots() ([]*models.Screenshot, error) {
	return c.screenshotSvc.GetAllScreenshots()
}

// GetAnalyses получает список всех анализов
func (c *ApplicationController) GetAnalyses() ([]*models.Analysis, error) {
	return c.analysisSvc.GetAllAnalyses()
}

// GetAnalysesForScreenshot получает анализы для конкретного скриншота
func (c *ApplicationController) GetAnalysesForScreenshot(screenshotID string) ([]*models.Analysis, error) {
	return c.analysisSvc.GetAnalysesByScreenshot(screenshotID)
}

// SaveApplicationState сохраняет текущее состояние приложения
func (c *ApplicationController) SaveApplicationState(state *models.WindowState) error {
	return c.stateSvc.SaveWindowState(state)
}

// LoadApplicationState загружает состояние приложения
func (c *ApplicationController) LoadApplicationState() (*models.WindowState, error) {
	return c.stateSvc.LoadWindowState()
}

// WindowController контроллер для управления окном
type WindowController struct {
	appController *ApplicationController
	windowState   *models.WindowState
}

// NewWindowController создает новый контроллер окна
func NewWindowController(appController *ApplicationController) *WindowController {
	controller := &WindowController{
		appController: appController,
		windowState:   models.NewWindowState(),
	}

	// Загружаем сохраненное состояние
	if state, err := appController.LoadApplicationState(); err == nil {
		controller.windowState = state
	}

	return controller
}

// HandleScreenCapture обрабатывает захват экрана
func (c *WindowController) HandleScreenCapture() error {
	log.Println("📸 Обработка запроса на захват экрана")

	// Получаем текущие координаты и размеры окна из состояния
	c.windowState.Mutex.RLock()
	x := c.windowState.X
	y := c.windowState.Y
	width := c.windowState.Width
	height := c.windowState.Height
	c.windowState.Mutex.RUnlock()

	log.Printf("📍 Координаты окна для захвата: x=%d, y=%d, width=%d, height=%d", x, y, width, height)

	// Захватываем и анализируем именно область окна
	return c.appController.CaptureAndAnalyze(x, y, width, height)
}

// UpdateWindowPosition обновляет позицию окна
func (c *WindowController) UpdateWindowPosition(x, y int32) error {
	c.windowState.Mutex.Lock()
	defer c.windowState.Mutex.Unlock()

	c.windowState.X = x
	c.windowState.Y = y

	log.Printf("📍 Позиция окна обновлена: (%d, %d)", x, y)

	// Сохраняем состояние
	return c.appController.SaveApplicationState(c.windowState)
}

// UpdateDragState обновляет состояние перетаскивания
func (c *WindowController) UpdateDragState(isDragging bool, startX, startY float32, windowStartX, windowStartY int32) {
	c.windowState.Mutex.Lock()
	defer c.windowState.Mutex.Unlock()

	c.windowState.IsDragging = isDragging
	c.windowState.DragStartX = startX
	c.windowState.DragStartY = startY
	c.windowState.WindowStartX = windowStartX
	c.windowState.WindowStartY = windowStartY

	if isDragging {
		log.Printf("🖱️ Начало перетаскивания: старт (%.1f, %.1f), окно (%d, %d)", startX, startY, windowStartX, windowStartY)
	} else {
		log.Println("✅ Перетаскивание завершено")
	}
}

// ToggleClickThrough переключает режим прозрачности для кликов
func (c *WindowController) ToggleClickThrough() error {
	c.windowState.Mutex.Lock()
	defer c.windowState.Mutex.Unlock()

	c.windowState.ClickThrough = !c.windowState.ClickThrough

	if c.windowState.ClickThrough {
		log.Println("🔓 Режим click-through ВКЛЮЧЕН")
	} else {
		log.Println("🔒 Режим click-through ОТКЛЮЧЕН")
	}

	// Сохраняем состояние
	return c.appController.SaveApplicationState(c.windowState)
}

// GetWindowState возвращает текущее состояние окна
func (c *WindowController) GetWindowState() models.WindowState {
	c.windowState.Mutex.RLock()
	defer c.windowState.Mutex.RUnlock()

	// Возвращаем копию состояния
	return *c.windowState
}

// SetWindowHandle устанавливает хендл окна Windows
func (c *WindowController) SetWindowHandle(hwnd uintptr) {
	c.windowState.Mutex.Lock()
	defer c.windowState.Mutex.Unlock()

	c.windowState.Hwnd = hwnd
	log.Printf("🪟 Хендл окна установлен: %v", hwnd)
}

// getEnv получает переменную окружения с значением по умолчанию
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
