package service

import (
	"context"
	"fmt"
	"log"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"testtask/config"
)

// GlobalHotkeyService сервис для регистрации глобальных горячих клавиш
type GlobalHotkeyService struct {
	config         *config.Config
	isRunning      bool
	ctx            context.Context
	cancel         context.CancelFunc
	mutex          sync.RWMutex
	handlers       map[string]func()
	registeredKeys []RegisteredHotkey
}

// RegisteredHotkey представляет зарегистрированную горячую клавишу
type RegisteredHotkey struct {
	ID          int
	Modifiers   uint32
	VKey        uint32
	Description string
}

// Windows API constants
const (
	MOD_ALT     = 0x0001
	MOD_CONTROL = 0x0002
	MOD_SHIFT   = 0x0004
	MOD_WIN     = 0x0008
	WM_HOTKEY   = 0x0312

	// Virtual Key Codes
	VK_F12   = 0x7B
	VK_H     = 0x48
	VK_Q     = 0x51
	VK_S     = 0x53
	VK_T     = 0x54
	VK_B     = 0x42
	VK_SPACE = 0x20
)

var (
	user32             = syscall.NewLazyDLL("user32.dll")
	kernel32           = syscall.NewLazyDLL("kernel32.dll")
	registerHotKey     = user32.NewProc("RegisterHotKey")
	unregisterHotKey   = user32.NewProc("UnregisterHotKey")
	getMessage         = user32.NewProc("GetMessageW")
	getCurrentThreadId = kernel32.NewProc("GetCurrentThreadId")
)

// MSG структура Windows сообщения
type MSG struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
}

// NewGlobalHotkeyService создает новый сервис глобальных горячих клавиш
func NewGlobalHotkeyService(cfg *config.Config) *GlobalHotkeyService {
	ctx, cancel := context.WithCancel(context.Background())

	return &GlobalHotkeyService{
		config:   cfg,
		ctx:      ctx,
		cancel:   cancel,
		handlers: make(map[string]func()),
	}
}

// RegisterHotkey регистрирует глобальную горячую клавишу
func (s *GlobalHotkeyService) RegisterHotkey(name string, modifiers uint32, vKey uint32, handler func()) error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("глобальные горячие клавиши поддерживаются только на Windows")
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	// Получаем ID для горячей клавиши
	hotkeyID := len(s.registeredKeys) + 1

	// Регистрируем горячую клавишу в Windows
	ret, _, err := registerHotKey.Call(
		0, // hWnd (NULL для текущего потока)
		uintptr(hotkeyID),
		uintptr(modifiers),
		uintptr(vKey),
	)

	if ret == 0 {
		return fmt.Errorf("не удалось зарегистрировать горячую клавишу %s: %v", name, err)
	}

	// Сохраняем информацию о горячей клавише
	hotkey := RegisteredHotkey{
		ID:          hotkeyID,
		Modifiers:   modifiers,
		VKey:        vKey,
		Description: name,
	}

	s.registeredKeys = append(s.registeredKeys, hotkey)
	s.handlers[name] = handler

	log.Printf("✅ Зарегистрирована горячая клавиша: %s (ID: %d)", name, hotkeyID)
	return nil
}

// UnregisterAll отменяет регистрацию всех горячих клавиш
func (s *GlobalHotkeyService) UnregisterAll() {
	if runtime.GOOS != "windows" {
		return
	}

	s.mutex.Lock()
	defer s.mutex.Unlock()

	for _, hotkey := range s.registeredKeys {
		unregisterHotKey.Call(0, uintptr(hotkey.ID))
		log.Printf("🗑️ Отменена регистрация горячей клавиши: %s (ID: %d)", hotkey.Description, hotkey.ID)
	}

	s.registeredKeys = nil
	s.handlers = make(map[string]func())
}

// Start запускает сервис обработки горячих клавиш
func (s *GlobalHotkeyService) Start() error {
	if runtime.GOOS != "windows" {
		return fmt.Errorf("глобальные горячие клавиши поддерживаются только на Windows")
	}

	s.mutex.Lock()
	if s.isRunning {
		s.mutex.Unlock()
		return fmt.Errorf("сервис уже запущен")
	}
	s.isRunning = true
	s.mutex.Unlock()

	log.Println("🎮 Запуск сервиса глобальных горячих клавиш...")

	// Запускаем горутину для обработки сообщений Windows
	go s.messageLoop()

	return nil
}

// Stop останавливает сервис
func (s *GlobalHotkeyService) Stop() {
	s.mutex.Lock()
	if !s.isRunning {
		s.mutex.Unlock()
		return
	}
	s.isRunning = false
	s.mutex.Unlock()

	log.Println("🛑 Остановка сервиса глобальных горячих клавиш...")

	// Отменяем все горячие клавиши
	s.UnregisterAll()

	// Отменяем контекст
	s.cancel()
}

// messageLoop обрабатывает сообщения Windows о горячих клавишах
func (s *GlobalHotkeyService) messageLoop() {
	log.Println("🔄 Запущен цикл обработки сообщений Windows...")

	for {
		select {
		case <-s.ctx.Done():
			log.Println("🏁 Завершение цикла обработки сообщений...")
			return
		default:
			// Обрабатываем сообщения Windows
			var msg MSG
			ret, _, _ := getMessage.Call(
				uintptr(unsafe.Pointer(&msg)),
				0, // hWnd
				0, // wMsgFilterMin
				0, // wMsgFilterMax
			)

			if ret == 0 { // WM_QUIT
				log.Println("🏁 Получено сообщение WM_QUIT")
				return
			}

			if ret == ^uintptr(0) { // -1, ошибка
				log.Println("❌ Ошибка получения сообщения Windows")
				time.Sleep(10 * time.Millisecond)
				continue
			}

			// Проверяем, является ли это сообщением о горячей клавише
			if msg.Message == WM_HOTKEY {
				s.handleHotkeyMessage(int(msg.WParam))
			}
		}
	}
}

// handleHotkeyMessage обрабатывает сообщение о нажатии горячей клавиши
func (s *GlobalHotkeyService) handleHotkeyMessage(hotkeyID int) {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	// Находим горячую клавишу по ID
	for _, hotkey := range s.registeredKeys {
		if hotkey.ID == hotkeyID {
			log.Printf("🎯 Нажата горячая клавиша: %s (ID: %d)", hotkey.Description, hotkeyID)

			// Вызываем соответствующий обработчик
			if handler, exists := s.handlers[hotkey.Description]; exists {
				// Запускаем обработчик в отдельной горутине для избежания блокировки
				go handler()
			} else {
				log.Printf("⚠️ Не найден обработчик для горячей клавиши: %s", hotkey.Description)
			}
			break
		}
	}
}

// IsRunning возвращает статус запуска сервиса
func (s *GlobalHotkeyService) IsRunning() bool {
	s.mutex.RLock()
	defer s.mutex.RUnlock()
	return s.isRunning
}

// GetRegisteredHotkeys возвращает список зарегистрированных горячих клавиш
func (s *GlobalHotkeyService) GetRegisteredHotkeys() []RegisteredHotkey {
	s.mutex.RLock()
	defer s.mutex.RUnlock()

	result := make([]RegisteredHotkey, len(s.registeredKeys))
	copy(result, s.registeredKeys)
	return result
}
