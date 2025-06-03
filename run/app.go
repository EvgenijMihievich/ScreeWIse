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
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"testtask/config"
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

	// Проверяем, поддерживает ли драйвер desktop extension
	if drv, ok := a.fyneApp.Driver().(desktop.Driver); ok {
		// Создаем окно без рамки (splash window)
		a.fyneWindow = drv.CreateSplashWindow()
		a.fyneWindow.SetTitle(a.config.Window.Title)
		a.fyneWindow.Resize(fyne.NewSize(
			float32(a.config.Window.Width),
			float32(a.config.Window.Height),
		))
	} else {
		// Fallback для случаев, когда desktop extension недоступен
		a.fyneWindow = a.fyneApp.NewWindow(a.config.Window.Title)
		a.fyneWindow.Resize(fyne.NewSize(
			float32(a.config.Window.Width),
			float32(a.config.Window.Height),
		))
	}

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

	// Создаем информационную метку с инструкциями (адаптивная)
	infoLabel := widget.NewRichTextFromMarkdown(`
## 🖼️ Transparent Screenshot Tool

**Управление:**
- **ПКМ** - захватить скриншот области + анализ GigaChat  
- **Ctrl + ↑↓←→** - перемещение окна стрелками

**Статус:** Click-through режим активен (постоянно)
💾 Скриншоты: ./screenshots/
📄 Анализы: ./analysis/

📏 **Размер окна изменяется!** Потяните за края.
`)

	// Создаем адаптивный контейнер
	content := container.NewBorder(
		nil, nil, nil, nil, // Без границ
		container.NewStack(
			background,                     // Прозрачный фон на заднем плане (растягивается автоматически)
			container.NewCenter(infoLabel), // Информация по центру
		),
	)

	a.fyneWindow.SetContent(content)
	return nil
}

// initWindowService инициализирует сервис окна
func (a *App) initWindowService() error {
	a.windowService = window.NewService(a.config, a.windowController)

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
	a.logger.Info("⌨️ Для перемещения окна используйте Ctrl + стрелки (↑↓←→)")
	a.logger.Info("🔓 Click-through режим активен постоянно")

	// Запускаем главный цикл Fyne
	a.fyneApp.Run()

	return nil
}

// startEventHandlers запускает обработчики событий
func (a *App) startEventHandlers() {
	// Обработчик событий клавиатуры (стрелки)
	a.wg.Add(1)
	go func() {
		defer a.wg.Done()
		a.handleKeyboardEvents()
	}()

	a.logger.Info("Обработчики событий запущены")
}

// handleKeyboardEvents обрабатывает события клавиатуры (стрелки)
func (a *App) handleKeyboardEvents() {
	a.logger.Debug("Запущен обработчик событий клавиатуры")

	keyboardChan := a.windowService.GetKeyboardChannel()

	for {
		select {
		case <-a.ctx.Done():
			a.logger.Debug("Обработчик событий клавиатуры завершен")
			return

		case event := <-keyboardChan:
			if event == nil {
				continue
			}

			a.logger.Debug("Получено событие клавиатуры: %s, направление: %s",
				event.Type.String(), event.Direction.String())

			switch event.Type {
			case models.KeyboardArrowMove:
				if err := a.windowService.ProcessArrowMove(event.Direction); err != nil {
					a.logger.Error("Ошибка обработки перемещения стрелками: %v", err)
				}

			case models.KeyboardHotKey:
				a.logger.Info("🔥 Обработка горячей клавиши")
				// Здесь можно добавить обработку других горячих клавиш в будущем

			default:
				a.logger.Warn("Неизвестный тип события клавиатуры: %s", event.Type.String())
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
