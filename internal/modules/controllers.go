package modules

import (
	"fmt"
	"log"
	"time"

	"testtask/config"
	"testtask/internal/models"
)

// ApplicationController главный контроллер приложения
type ApplicationController struct {
	config           *config.Config
	screenshotSvc    *ScreenshotService
	analysisSvc      *AnalysisService
	windowController *WindowController
}

// NewApplicationController создает новый контроллер приложения
func NewApplicationController(cfg *config.Config) *ApplicationController {
	screenshotSvc := NewScreenshotService(cfg)
	analysisSvc := NewAnalysisService(cfg)

	return &ApplicationController{
		config:        cfg,
		screenshotSvc: screenshotSvc,
		analysisSvc:   analysisSvc,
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

	// Анализируем изображение и сохраняем результат
	analysis, err := c.analysisSvc.AnalyzeAndSave(screenshot.Image, screenshot.ID)
	if err != nil {
		log.Printf("❌ Ошибка анализа изображения: %v", err)
		return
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

// WindowController контроллер для управления окном
type WindowController struct {
	appController      *ApplicationController
	windowState        *models.WindowState
	coordinateProvider models.WindowCoordinateProvider
}

// NewWindowController создает новый контроллер окна
func NewWindowController(appController *ApplicationController) *WindowController {
	return &WindowController{
		appController: appController,
		windowState:   models.NewWindowState(),
	}
}

// SetCoordinateProvider устанавливает провайдер координат
func (c *WindowController) SetCoordinateProvider(provider models.WindowCoordinateProvider) {
	c.coordinateProvider = provider
}

// HandleScreenCapture обрабатывает захват экрана
func (c *WindowController) HandleScreenCapture() error {
	log.Println("📸 Обработка запроса на захват экрана")

	// Получаем хендл окна
	c.windowState.Mutex.RLock()
	hwnd := c.windowState.Hwnd
	c.windowState.Mutex.RUnlock()

	// Если есть провайдер координат и хендл окна, получаем координаты окна
	if c.coordinateProvider != nil && hwnd != 0 {
		x, y, width, height, err := c.coordinateProvider.GetWindowRect(hwnd)
		if err == nil {
			log.Printf("📍 Координаты окна: x=%d, y=%d, width=%d, height=%d", x, y, width, height)

			// Обновляем состояние окна
			c.windowState.Mutex.Lock()
			c.windowState.X = x
			c.windowState.Y = y
			c.windowState.Width = width
			c.windowState.Height = height
			c.windowState.Mutex.Unlock()

			return c.appController.CaptureAndAnalyze(x, y, width, height)
		} else {
			log.Printf("⚠️ Ошибка получения координат окна: %v", err)
		}
	}

	// Fallback к координатам из состояния
	c.windowState.Mutex.RLock()
	x := c.windowState.X
	y := c.windowState.Y
	width := c.windowState.Width
	height := c.windowState.Height
	c.windowState.Mutex.RUnlock()

	log.Printf("📍 Используем координаты из состояния: x=%d, y=%d, width=%d, height=%d", x, y, width, height)
	return c.appController.CaptureAndAnalyze(x, y, width, height)
}

// UpdateWindowPosition обновляет позицию окна
func (c *WindowController) UpdateWindowPosition(x, y int32) {
	c.windowState.Mutex.Lock()
	defer c.windowState.Mutex.Unlock()

	c.windowState.X = x
	c.windowState.Y = y
	log.Printf("📍 Позиция окна обновлена: (%d, %d)", x, y)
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

	return nil
}

// GetWindowState возвращает текущее состояние окна
func (c *WindowController) GetWindowState() models.WindowState {
	c.windowState.Mutex.RLock()
	defer c.windowState.Mutex.RUnlock()
	return *c.windowState
}

// SetWindowHandle устанавливает хендл окна Windows
func (c *WindowController) SetWindowHandle(hwnd uintptr) {
	c.windowState.Mutex.Lock()
	defer c.windowState.Mutex.Unlock()

	c.windowState.Hwnd = hwnd
	log.Printf("🪟 Хендл окна установлен: %v", hwnd)
}

// GetApplicationController возвращает ссылку на ApplicationController
func (c *WindowController) GetApplicationController() *ApplicationController {
	return c.appController
}
