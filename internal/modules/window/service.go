package window

import (
	"fmt"
	"log"
	"sync"
	"time"

	"testtask/config"
	"testtask/internal/infrastructure/component"
	"testtask/internal/models"
	"testtask/internal/modules"
)

// Service сервис для управления окном
type Service struct {
	config           *config.Config
	state            *models.WindowState
	windowAPI        *component.WindowsAPI
	appController    *modules.ApplicationController
	windowController *modules.WindowController

	// Каналы для обработки событий
	keyboardChan chan *models.KeyboardEvent
	shutdownChan chan struct{}

	// Горутины
	wg                 sync.WaitGroup
	arrowKeyMonitoring bool
}

// NewService создает новый сервис окна
func NewService(cfg *config.Config, windowController *modules.WindowController) *Service {
	s := &Service{
		config:           cfg,
		state:            models.NewWindowState(),
		windowAPI:        component.NewWindowsAPI(),
		appController:    windowController.GetApplicationController(),
		windowController: windowController,
		keyboardChan:     make(chan *models.KeyboardEvent, 100),
		shutdownChan:     make(chan struct{}),
	}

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

	// Получаем координаты окна
	x, y, width, height, err := s.windowAPI.GetWindowRect(hwnd)
	if err != nil {
		return fmt.Errorf("не удалось получить размеры окна: %v", err)
	}

	log.Printf("📍 Инициализация с координатами окна: x=%d, y=%d, width=%d, height=%d", x, y, width, height)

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

	// Принудительно включаем click-through режим
	s.state.ClickThrough = true

	// Обновляем состояние в windowController напрямую
	s.state.Mutex.Lock()
	s.state.ClickThrough = true
	s.state.Mutex.Unlock()

	// Устанавливаем прозрачность с постоянным click-through
	err := s.windowAPI.SetWindowTransparency(
		s.state.Hwnd,
		s.config.Window.Transparency,
		true, // Всегда click-through
	)
	if err != nil {
		return fmt.Errorf("не удалось установить прозрачность: %v", err)
	}

	// Делаем окно поверх всех
	if err := s.windowAPI.SetWindowTopmost(s.state.Hwnd); err != nil {
		return fmt.Errorf("не удалось установить окно поверх всех: %v", err)
	}

	// Запускаем мониторинг клавиш стрелок
	s.startArrowKeyMonitoring()

	log.Println("✅ Прозрачность с постоянным click-through настроена")
	return nil
}

// HandleKeyboardEvent обрабатывает события клавиатуры
func (s *Service) HandleKeyboardEvent(event *models.KeyboardEvent) error {
	// Отправляем событие в канал для обработки
	select {
	case s.keyboardChan <- event:
		return nil
	default:
		return fmt.Errorf("канал событий клавиатуры переполнен")
	}
}

// ProcessArrowMove обрабатывает перемещение окна стрелками
func (s *Service) ProcessArrowMove(direction models.ArrowDirection) error {
	if s.state.Hwnd == 0 {
		return fmt.Errorf("окно не инициализировано")
	}

	// Получаем текущую позицию окна
	currentX, currentY, _, _, err := s.windowAPI.GetWindowRect(s.state.Hwnd)
	if err != nil {
		return fmt.Errorf("не удалось получить позицию окна: %v", err)
	}

	// Определяем шаг перемещения (можно сделать настраиваемым)
	step := int32(40)

	// Вычисляем новую позицию
	var newX, newY int32
	switch direction {
	case models.ArrowUp:
		newX, newY = currentX, currentY-step
	case models.ArrowDown:
		newX, newY = currentX, currentY+step
	case models.ArrowLeft:
		newX, newY = currentX-step, currentY
	case models.ArrowRight:
		newX, newY = currentX+step, currentY
	default:
		return fmt.Errorf("неизвестное направление: %v", direction)
	}

	// Перемещаем окно
	if err := s.windowAPI.MoveWindow(s.state.Hwnd, newX, newY); err != nil {
		return fmt.Errorf("не удалось переместить окно: %v", err)
	}

	// Обновляем состояние
	s.windowController.UpdateWindowPosition(newX, newY)

	log.Printf("🏃 Окно перемещено %s: (%d, %d) -> (%d, %d)",
		direction.String(), currentX, currentY, newX, newY)

	return nil
}

// startArrowKeyMonitoring запускает мониторинг клавиш стрелок
func (s *Service) startArrowKeyMonitoring() {
	if s.arrowKeyMonitoring {
		return
	}

	s.arrowKeyMonitoring = true
	s.wg.Add(1)

	go func() {
		defer s.wg.Done()
		defer func() { s.arrowKeyMonitoring = false }()

		log.Println("⌨️ Запущено прослушивание клавиш Ctrl + стрелки...")

		var lastDirection models.ArrowDirection = 255 // Невалидное значение для инициализации
		var lastPressed bool = false

		for s.arrowKeyMonitoring {
			select {
			case <-s.shutdownChan:
				return
			default:
				// Проверяем клавиши стрелок каждые 50ms для более отзывчивого управления
				time.Sleep(50 * time.Millisecond)

				directionInt, pressed := s.windowAPI.CheckCtrlArrowPressed()
				direction := models.ArrowDirection(directionInt)

				if pressed && (!lastPressed || direction != lastDirection) {
					log.Printf("⌨️ Обнаружена комбинация Ctrl + %s", direction.String())

					// Создаем событие клавиатуры
					keyEvent := &models.KeyboardEvent{
						Type:      models.KeyboardArrowMove,
						Direction: direction,
						Time:      time.Now(),
					}

					// Отправляем событие в канал
					select {
					case s.keyboardChan <- keyEvent:
					default:
						log.Println("⚠️ Канал событий клавиатуры переполнен")
					}

					lastDirection = direction
				}

				lastPressed = pressed

				// Если клавиши отпущены, сбрасываем состояние
				if !pressed {
					lastDirection = 255
				}
			}
		}

		log.Println("⌨️ Прослушивание клавиш стрелок завершено")
	}()
}

// stopArrowKeyMonitoring останавливает мониторинг клавиш стрелок
func (s *Service) stopArrowKeyMonitoring() {
	if !s.arrowKeyMonitoring {
		return
	}

	s.arrowKeyMonitoring = false
}

// GetKeyboardChannel возвращает канал событий клавиатуры
func (s *Service) GetKeyboardChannel() <-chan *models.KeyboardEvent {
	return s.keyboardChan
}

// GetState возвращает текущее состояние окна
func (s *Service) GetState() models.WindowState {
	return s.windowController.GetWindowState()
}

// Shutdown завершает работу сервиса
func (s *Service) Shutdown() {
	log.Println("🛑 Завершение работы сервиса окна...")

	// Останавливаем мониторинг
	s.stopArrowKeyMonitoring()

	// Закрываем каналы
	close(s.shutdownChan)

	// Ждем завершения горутин
	s.wg.Wait()

	log.Println("✅ Сервис окна завершен")
}

// GetWindowRect реализует интерфейс WindowCoordinateProvider
func (s *Service) GetWindowRect(hwnd uintptr) (x, y, width, height int32, err error) {
	return s.windowAPI.GetWindowRect(hwnd)
}
