package run

import (
	"context"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"image/color"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"testtask/config"
	"testtask/internal/infrastructure/handlers"
	"testtask/internal/infrastructure/logs"
	"testtask/internal/models"
	"testtask/internal/modules"
	"testtask/internal/modules/window"
)

// App представляет основное приложение
type App struct {
	config           *config.Config
	logger           *logs.Logger
	fyneApp          fyne.App
	fyneWindow       fyne.Window
	windowService    *window.Service
	mouseHandler     *handlers.MouseHandler
	appController    *modules.ApplicationController
	windowController *modules.WindowController

	// Каналы для управления
	ctx       context.Context
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	isRunning bool
}

// NewApp создает новое приложение
func NewApp() *App {
	cfg := config.Load()

	app := &App{
		config: cfg,
	}

	app.ctx, app.cancel = context.WithCancel(context.Background())
	return app
}

// Initialize инициализирует все компоненты приложения
func (a *App) Initialize() error {
	log.Println("🚀 Инициализация приложения...")

	// Инициализируем логгер
	if err := a.initLogger(); err != nil {
		return fmt.Errorf("ошибка инициализации логгера: %v", err)
	}

	a.logger.Info("Начало инициализации приложения")

	// Создаем директории
	if err := a.createDirectories(); err != nil {
		a.logger.Error("Ошибка создания директорий: %v", err)
		return err
	}

	// Инициализируем контроллеры
	if err := a.initControllers(); err != nil {
		a.logger.Error("Ошибка инициализации контроллеров: %v", err)
		return err
	}

	// Инициализируем Fyne приложение
	if err := a.initFyneApp(); err != nil {
		a.logger.Error("Ошибка инициализации Fyne: %v", err)
		return err
	}

	// Инициализируем сервис окна
	if err := a.initWindowService(); err != nil {
		a.logger.Error("Ошибка инициализации сервиса окна: %v", err)
		return err
	}

	a.logger.Info("✅ Инициализация приложения завершена успешно")
	return nil
}

// initLogger инициализирует систему логирования
func (a *App) initLogger() error {
	a.logger = logs.NewLogger(logs.INFO)

	// Также инициализируем глобальный логгер
	if err := logs.InitGlobalLogger(logs.INFO); err != nil {
		return err
	}

	return nil
}

// createDirectories создает необходимые директории
func (a *App) createDirectories() error {
	dirs := []string{
		a.config.Files.ScreenshotDir,
		a.config.Files.AnalysisDir,
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return fmt.Errorf("не удалось создать директорию %s: %v", dir, err)
		}
	}

	a.logger.Info("Директории созданы: %v", dirs)
	return nil
}

// initControllers инициализирует контроллеры
func (a *App) initControllers() error {
	a.appController = modules.NewApplicationController(a.config)
	a.windowController = modules.NewWindowController(a.appController)
	a.appController.SetWindowController(a.windowController)

	a.logger.Info("Контроллеры инициализированы")
	return nil
}

// initFyneApp инициализирует Fyne приложение
func (a *App) initFyneApp() error {
	a.fyneApp = app.New()
	a.fyneApp.SetIcon(nil) // Можно добавить иконку

	// Создаем окно с настройками из конфигурации
	a.fyneWindow = a.fyneApp.NewWindow(a.config.Window.Title)
	a.fyneWindow.Resize(fyne.NewSize(
		float32(a.config.Window.Width),
		float32(a.config.Window.Height),
	))
	// Убираем фиксированный размер, разрешаем изменение размеров
	// a.fyneWindow.SetFixedSize(true)
	a.fyneWindow.CenterOnScreen()

	// Создаем прозрачный контент
	if err := a.setupWindowContent(); err != nil {
		return fmt.Errorf("ошибка настройки контента окна: %v", err)
	}

	a.logger.Info("Fyne приложение инициализировано")
	return nil
}

// setupWindowContent настраивает содержимое окна
func (a *App) setupWindowContent() error {
	// Создаем адаптивный прозрачный фон
	background := canvas.NewRectangle(color.RGBA{R: 0, G: 0, B: 0, A: 1}) // Почти прозрачный черный

	// Создаем адаптивную видимую рамку для демонстрации области
	border := canvas.NewRectangle(color.RGBA{R: 0, G: 255, B: 255, A: 80}) // Циан полупрозрачный
	border.StrokeColor = color.RGBA{R: 255, G: 255, B: 0, A: 150}          // Желтая рамка
	border.StrokeWidth = 2
	border.FillColor = color.RGBA{R: 0, G: 0, B: 0, A: 30} // Почти прозрачная заливка

	// Создаем информационную метку с инструкциями (адаптивная)
	infoLabel := widget.NewRichTextFromMarkdown(`
## 🖼️ Transparent Screenshot Tool

**Управление:**
- **ЛКМ** - перетащить окно
- **ПКМ** - захватить скриншот области + анализ GigaChat  
- **СКМ** - переключить click-through режим
- **Ctrl+Alt+F12** - выйти из click-through

**Статус:** Готов к работе
💾 Скриншоты: ./screenshots/
📄 Анализы: ./analysis/

📏 **Размер окна изменяется!** Потяните за края.
`)

	// Создаем обработчик мыши (инициализируем после создания windowService)
	a.mouseHandler = handlers.NewMouseHandler(nil) // Пока передаем nil

	// Создаем адаптивный контейнер - обработчик мыши должен быть поверх всего
	content := container.NewBorder(
		nil, nil, nil, nil, // Без границ
		container.NewStack(
			background,                     // Прозрачный фон на заднем плане (растягивается автоматически)
			border,                         // Видимая рамка (растягивается автоматически)
			container.NewCenter(infoLabel), // Информация по центру
		),
	)

	// Добавляем обработчик мыши как overlay
	contentWithMouse := container.NewStack(
		content,
		a.mouseHandler, // Обработчик событий поверх всего
	)

	a.fyneWindow.SetContent(contentWithMouse)
	return nil
}

// initWindowService инициализирует сервис окна
func (a *App) initWindowService() error {
	a.windowService = window.NewService(a.config, a.windowController)

	// Подключаем windowService к mouseHandler
	if a.mouseHandler != nil {
		a.mouseHandler.SetWindowService(a.windowService)
	}

	// Устанавливаем windowService как провайдер координат для windowController
	a.windowController.SetCoordinateProvider(a.windowService)

	// Показываем окно
	a.fyneWindow.Show()

	// Небольшая задержка для инициализации окна как в оригинале
	time.Sleep(500 * time.Millisecond)

	// Пытаемся настроить Windows API (не критично для работы)
	go func() {
		// Даём больше времени для полной инициализации Fyne
		time.Sleep(1 * time.Second)

		a.logger.Info("Попытка инициализации Windows API...")

		// Инициализируем Windows API
		if err := a.windowService.InitializeWindow(a.config.Window.Title); err != nil {
			a.logger.Warn("Windows API недоступно: %v", err)
			a.logger.Info("Приложение продолжит работу без прозрачности")
			return
		}

		// Настраиваем прозрачность
		if err := a.windowService.SetupTransparency(a.config.Window.Title); err != nil {
			a.logger.Warn("Ошибка настройки прозрачности: %v", err)
		} else {
			a.logger.Info("✅ Windows API инициализирован")
		}
	}()

	a.logger.Info("Сервис окна инициализирован")
	return nil
}

// Run запускает приложение
func (a *App) Run() error {
	if a.isRunning {
		return fmt.Errorf("приложение уже запущено")
	}

	a.isRunning = true
	a.logger.Info("🚀 Запуск приложения...")

	// Запускаем обработчики событий
	a.startEventHandlers()

	// Настраиваем обработку сигналов
	a.setupSignalHandling()

	a.logger.Info("✅ Приложение запущено и готово к работе")
	a.logger.Info("🎯 Для захвата скриншота нажмите правую кнопку мыши в области окна")
	a.logger.Info("🔄 Для переключения режима click-through нажмите среднюю кнопку мыши")

	// Запускаем главный цикл Fyne
	a.fyneApp.Run()

	return nil
}

// startEventHandlers запускает обработчики событий
func (a *App) startEventHandlers() {
	// Обработчик событий мыши
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		a.handleMouseEvents()
	}()

	// Обработчик горячих клавиш
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		a.handleHotKeys()
	}()

	a.logger.Info("Обработчики событий запущены")
}

// handleMouseEvents обрабатывает события мыши
func (a *App) handleMouseEvents() {
	a.logger.Debug("Запущен обработчик событий мыши")

	eventChan := a.windowService.GetEventChannel()

	for {
		select {
		case <-a.ctx.Done():
			a.logger.Debug("Обработчик событий мыши завершен")
			return

		case event := <-eventChan:
			if event == nil {
				continue
			}

			a.logger.Debug("Получено событие мыши: %s в позиции (%.1f, %.1f)",
				event.Type.String(), event.X, event.Y)

			switch event.Type {
			case models.MouseDown:
				if err := a.windowService.ProcessMouseDown(event); err != nil {
					a.logger.Error("Ошибка обработки нажатия мыши: %v", err)
				}

			case models.MouseMove:
				if err := a.windowService.ProcessMouseMove(event); err != nil {
					a.logger.Error("Ошибка обработки движения мыши: %v", err)
				}

			case models.MouseUp:
				if err := a.windowService.ProcessMouseUp(event); err != nil {
					a.logger.Error("Ошибка обработки отпускания мыши: %v", err)
				}
			}
		}
	}
}

// handleHotKeys обрабатывает горячие клавиши
func (a *App) handleHotKeys() {
	a.logger.Debug("Запущен обработчик горячих клавиш")

	hotKeyChan := a.windowService.GetHotKeyChannel()

	for {
		select {
		case <-a.ctx.Done():
			a.logger.Debug("Обработчик горячих клавиш завершен")
			return

		case triggered := <-hotKeyChan:
			if triggered {
				a.logger.Info("🔥 Обнаружена комбинация Ctrl+Alt+F12")

				// Переключаем режим click-through
				if err := a.windowService.ToggleClickThrough(); err != nil {
					a.logger.Error("Ошибка переключения click-through: %v", err)
				}
			}
		}
	}
}

// setupSignalHandling настраивает обработку системных сигналов
func (a *App) setupSignalHandling() {
	sigChan := make(chan os.Signal, 1)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)

	go func() {
		sig := <-sigChan
		a.logger.Info("Получен сигнал %s, завершаем приложение...", sig)
		a.Shutdown()
	}()
}

// Shutdown корректно завершает работу приложения
func (a *App) Shutdown() {
	if !a.isRunning {
		return
	}

	a.logger.Info("🛑 Начало корректного завершения приложения...")
	a.isRunning = false

	// Отменяем контекст
	a.cancel()

	// Завершаем сервис окна
	if a.windowService != nil {
		a.windowService.Shutdown()
	}

	// Ждем завершения горутин
	done := make(chan struct{})
	go func() {
		a.wg.Wait()
		close(done)
	}()

	// Ждем завершения с таймаутом
	select {
	case <-done:
		a.logger.Info("✅ Все горутины завершены")
	case <-time.After(5 * time.Second):
		a.logger.Warn("⚠️ Таймаут ожидания завершения горутин")
	}

	// Закрываем логгер
	if a.logger != nil {
		a.logger.Info("👋 Приложение завершено")
		a.logger.Close()
	}

	// Завершаем Fyne приложение
	if a.fyneApp != nil {
		a.fyneApp.Quit()
	}

	os.Exit(0)
}

// GetLogger возвращает логгер приложения
func (a *App) GetLogger() *logs.Logger {
	return a.logger
}

// GetConfig возвращает конфигурацию приложения
func (a *App) GetConfig() *config.Config {
	return a.config
}

// GetApplicationController возвращает контроллер приложения
func (a *App) GetApplicationController() *modules.ApplicationController {
	return a.appController
}

// GetWindowController возвращает контроллер окна
func (a *App) GetWindowController() *modules.WindowController {
	return a.windowController
}

// IsRunning возвращает статус работы приложения
func (a *App) IsRunning() bool {
	return a.isRunning
}
