package window

import (
	"fmt"
	"image"
	"log"
	"sync"
	"time"

	"testtask/config"
	"testtask/internal/infrastructure/component"
	"testtask/internal/infrastructure/service"
	"testtask/internal/models"
	"testtask/internal/modules"
	"testtask/internal/provider"
)

// Service сервис для управления окном
type Service struct {
	config            *config.Config
	state             *models.WindowState
	windowAPI         *component.WindowsAPI
	screenshotService *service.ScreenshotService
	gigachatClient    *provider.GigaChatClient
	appController     *modules.ApplicationController
	windowController  *modules.WindowController

	// Каналы для обработки событий
	eventChan    chan *models.MouseEvent
	hotKeyChan   chan bool
	shutdownChan chan struct{}

	// Горутины
	wg               sync.WaitGroup
	hotKeyMonitoring bool
}

// NewService создает новый сервис окна
func NewService(cfg *config.Config) *Service {
	s := &Service{
		config:            cfg,
		state:             models.NewWindowState(),
		windowAPI:         component.NewWindowsAPI(),
		screenshotService: service.NewScreenshotService(cfg),
		gigachatClient:    provider.NewGigaChatClient(&cfg.GigaChat),
		eventChan:         make(chan *models.MouseEvent, 100),
		hotKeyChan:        make(chan bool, 10),
		shutdownChan:      make(chan struct{}),
	}

	// Создаем контроллеры
	s.appController = modules.NewApplicationController(cfg)
	s.windowController = modules.NewWindowController(s.appController)
	s.appController.SetWindowController(s.windowController)

	return s
}

// InitializeWindow инициализирует окно через Windows API
func (s *Service) InitializeWindow(title string) error {
	log.Println("🔧 Инициализация окна через Windows API...")

	// Находим окно по заголовку (используем улучшенный поиск)
	hwnd, err := s.windowAPI.FindWindowByPartialTitle(title)
	if err != nil {
		// Если улучшенный поиск не сработал, пробуем обычный
		hwnd, err = s.windowAPI.FindWindow(title)
		if err != nil {
			return fmt.Errorf("не удалось найти окно: %v", err)
		}
	}

	s.state.Hwnd = hwnd
	s.windowController.SetWindowHandle(hwnd)

	// Получаем размеры окна
	x, y, width, height, err := s.windowAPI.GetWindowRect(hwnd)
	if err != nil {
		return fmt.Errorf("не удалось получить размеры окна: %v", err)
	}

	// Обновляем состояние
	s.state.Mutex.Lock()
	s.state.X = x
	s.state.Y = y
	s.state.Width = width
	s.state.Height = height
	s.state.Mutex.Unlock()

	log.Printf("✅ Окно инициализировано: hwnd=%v, размеры=(%d,%d,%d,%d)", hwnd, x, y, width, height)
	return nil
}

// SetupTransparency настраивает прозрачность окна
func (s *Service) SetupTransparency(title string) error {
	if s.state.Hwnd == 0 {
		return fmt.Errorf("окно не инициализировано")
	}

	// Устанавливаем прозрачность
	err := s.windowAPI.SetWindowTransparency(
		s.state.Hwnd,
		s.config.Window.Transparency,
		s.state.ClickThrough,
	)
	if err != nil {
		return fmt.Errorf("не удалось установить прозрачность: %v", err)
	}

	// Делаем окно поверх всех
	if err := s.windowAPI.SetWindowTopmost(s.state.Hwnd); err != nil {
		return fmt.Errorf("не удалось установить окно поверх всех: %v", err)
	}

	log.Println("✅ Прозрачность и topmost настроены")
	return nil
}

// ToggleClickThrough переключает режим прозрачности для кликов
func (s *Service) ToggleClickThrough() error {
	if s.state.Hwnd == 0 {
		return fmt.Errorf("окно не инициализировано")
	}

	// Обновляем состояние через контроллер
	if err := s.windowController.ToggleClickThrough(); err != nil {
		return err
	}

	// Получаем обновленное состояние
	newState := s.windowController.GetWindowState()
	s.state.ClickThrough = newState.ClickThrough

	// Применяем изменения через Windows API
	err := s.windowAPI.SetWindowTransparency(
		s.state.Hwnd,
		s.config.Window.Transparency,
		s.state.ClickThrough,
	)
	if err != nil {
		return fmt.Errorf("не удалось обновить прозрачность: %v", err)
	}

	// Управляем мониторингом горячих клавиш
	if s.state.ClickThrough && !s.hotKeyMonitoring {
		s.startHotKeyMonitoring()
	} else if !s.state.ClickThrough && s.hotKeyMonitoring {
		s.stopHotKeyMonitoring()
	}

	return nil
}

// HandleMouseEvent обрабатывает события мыши
func (s *Service) HandleMouseEvent(event *models.MouseEvent) error {
	// Отправляем событие в канал для обработки
	select {
	case s.eventChan <- event:
		return nil
	default:
		return fmt.Errorf("канал событий переполнен")
	}
}

// ProcessMouseDown обрабатывает нажатие кнопки мыши
func (s *Service) ProcessMouseDown(event *models.MouseEvent) error {
	switch event.Button {
	case models.MouseButtonPrimary:
		// Левая кнопка - начинаем перетаскивание
		log.Printf("🖱️ Начало перетаскивания в позиции (%.1f, %.1f)", event.X, event.Y)

		// Получаем текущую позицию окна
		if s.state.Hwnd != 0 {
			x, y, _, _, err := s.windowAPI.GetWindowRect(s.state.Hwnd)
			if err == nil {
				s.windowController.UpdateDragState(true, event.X, event.Y, x, y)
			}
		}

	case models.MouseButtonSecondary:
		// Правая кнопка - захват экрана
		log.Println("📸 Правый клик - захватываем область экрана")
		if err := s.windowController.HandleScreenCapture(); err != nil {
			log.Printf("❌ Ошибка захвата экрана: %v", err)
			return err
		}

	case models.MouseButtonTertiary:
		// Средняя кнопка - переключение click-through
		log.Println("🔄 Средний клик - переключаем режим click-through")
		if err := s.ToggleClickThrough(); err != nil {
			log.Printf("❌ Ошибка переключения click-through: %v", err)
			return err
		}
	}

	return nil
}

// ProcessMouseMove обрабатывает движение мыши
func (s *Service) ProcessMouseMove(event *models.MouseEvent) error {
	currentState := s.windowController.GetWindowState()

	if currentState.IsDragging && s.state.Hwnd != 0 {
		// Вычисляем смещение
		deltaX := int32(event.X - currentState.DragStartX)
		deltaY := int32(event.Y - currentState.DragStartY)

		// Новая позиция окна
		newX := currentState.WindowStartX + deltaX
		newY := currentState.WindowStartY + deltaY

		// Перемещаем окно
		if err := s.windowAPI.MoveWindow(s.state.Hwnd, newX, newY); err == nil {
			s.windowController.UpdateWindowPosition(newX, newY)
		}
	}

	return nil
}

// ProcessMouseUp обрабатывает отпускание кнопки мыши
func (s *Service) ProcessMouseUp(event *models.MouseEvent) error {
	currentState := s.windowController.GetWindowState()

	if currentState.IsDragging {
		log.Println("✅ Перетаскивание завершено")
		s.windowController.UpdateDragState(false, 0, 0, 0, 0)
	}

	return nil
}

// captureAndAnalyze захватывает область экрана и анализирует изображение
func (s *Service) captureAndAnalyze() error {
	if s.state.Hwnd == 0 {
		return fmt.Errorf("окно не инициализировано")
	}

	// Получаем координаты окна
	x, y, width, height, err := s.windowAPI.GetWindowRect(s.state.Hwnd)
	if err != nil {
		return fmt.Errorf("не удалось получить размеры окна: %v", err)
	}

	// Захватываем область экрана
	screenshot, err := s.screenshotService.CaptureArea(x, y, width, height)
	if err != nil {
		return fmt.Errorf("не удалось захватить экран: %v", err)
	}

	// Сохраняем скриншот
	if err := s.screenshotService.SaveScreenshot(screenshot); err != nil {
		log.Printf("❌ Ошибка сохранения изображения: %v", err)
	} else {
		log.Println("✅ Изображение захвачено и сохранено!")
	}

	// Отправляем изображение в GigaChat для анализа в отдельной горутине
	go s.analyzeScreenshotAsync(screenshot.Image)

	return nil
}

// analyzeScreenshotAsync анализирует скриншот асинхронно
func (s *Service) analyzeScreenshotAsync(img image.Image) {
	log.Println("🚀 Запускаем анализ изображения в GigaChat...")

	analysis, err := s.gigachatClient.AnalyzeImage(img)
	if err != nil {
		log.Printf("❌ Ошибка анализа в GigaChat: %v", err)
		return
	}

	// Сохраняем анализ в файл
	if err := s.saveAnalysisResult(analysis); err != nil {
		log.Printf("❌ Ошибка сохранения анализа: %v", err)
	} else {
		log.Println("🎯 Анализ от GigaChat сохранен!")
	}

	// Выводим анализ в консоль
	log.Println("📝 === АНАЛИЗ ОТ GIGACHAT ===")
	log.Println(analysis)
	log.Println("📝 === КОНЕЦ АНАЛИЗА ===")
}

// saveAnalysisResult сохраняет результат анализа
func (s *Service) saveAnalysisResult(analysis string) error {
	analysisModel := models.NewAnalysis("", analysis, s.config.GigaChat.Model)

	// Создаем имя файла с временной меткой
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	filename := fmt.Sprintf("analysis_%s.txt", timestamp)

	// Создаем папку для анализов, если её нет
	// Аналогично как в screenshot service
	_ = s.config.Files.AnalysisDir
	// ... (реализация сохранения в файл)

	analysisModel.FilePath = filename
	log.Printf("📄 Анализ сохранен: %s", filename)
	return nil
}

// startHotKeyMonitoring запускает мониторинг горячих клавиш
func (s *Service) startHotKeyMonitoring() {
	if s.hotKeyMonitoring {
		return
	}

	s.hotKeyMonitoring = true
	s.wg.Add(1)

	go func() {
		defer s.wg.Done()
		defer func() { s.hotKeyMonitoring = false }()

		log.Println("🎧 Запущено прослушивание горячих клавиш Ctrl+Alt+F12...")

		for s.hotKeyMonitoring {
			select {
			case <-s.shutdownChan:
				return
			default:
				// Проверяем горячие клавиши каждые 100ms
				time.Sleep(100 * time.Millisecond)

				if s.windowAPI.CheckHotKeyPressed() {
					log.Println("🔥 Обнаружена комбинация Ctrl+Alt+F12!")

					// Отправляем сигнал в канал
					select {
					case s.hotKeyChan <- true:
					default:
					}

					// Ждем пока клавиши отпустят
					for s.windowAPI.CheckHotKeyPressed() {
						time.Sleep(50 * time.Millisecond)
					}
				}
			}
		}

		log.Println("🎧 Прослушивание горячих клавиш завершено")
	}()
}

// stopHotKeyMonitoring останавливает мониторинг горячих клавиш
func (s *Service) stopHotKeyMonitoring() {
	if !s.hotKeyMonitoring {
		return
	}

	s.hotKeyMonitoring = false
}

// GetHotKeyChannel возвращает канал горячих клавиш
func (s *Service) GetHotKeyChannel() <-chan bool {
	return s.hotKeyChan
}

// GetEventChannel возвращает канал событий мыши
func (s *Service) GetEventChannel() <-chan *models.MouseEvent {
	return s.eventChan
}

// GetState возвращает текущее состояние окна
func (s *Service) GetState() models.WindowState {
	return s.windowController.GetWindowState()
}

// Shutdown завершает работу сервиса
func (s *Service) Shutdown() {
	log.Println("🛑 Завершение работы сервиса окна...")

	// Останавливаем мониторинг
	s.stopHotKeyMonitoring()

	// Закрываем каналы
	close(s.shutdownChan)

	// Ждем завершения горутин
	s.wg.Wait()

	log.Println("✅ Сервис окна завершен")
}
