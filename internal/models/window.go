package models

import (
	"image"
	"sync"
	"time"
)

// WindowCoordinateProvider интерфейс для получения координат окна
type WindowCoordinateProvider interface {
	GetWindowRect(hwnd uintptr) (x, y, width, height int32, err error)
}

// WindowState представляет состояние прозрачного окна
type WindowState struct {
	// Позиция и размеры
	X      int32 `json:"x"`
	Y      int32 `json:"y"`
	Width  int32 `json:"width"`
	Height int32 `json:"height"`

	// Состояние окна
	Visible      bool  `json:"visible"`
	ClickThrough bool  `json:"click_through"`
	Transparency uint8 `json:"transparency"`

	// Состояние перетаскивания
	IsDragging   bool    `json:"is_dragging"`
	DragStartX   float32 `json:"drag_start_x"`
	DragStartY   float32 `json:"drag_start_y"`
	WindowStartX int32   `json:"window_start_x"`
	WindowStartY int32   `json:"window_start_y"`

	// Системные данные
	Hwnd             uintptr `json:"-"` // Хендл окна Windows (не сериализуется)
	HotKeyRegistered bool    `json:"hot_key_registered"`

	// Мьютекс для потокобезопасности
	Mutex sync.RWMutex `json:"-"`
}

// Screenshot представляет сделанный скриншот
type Screenshot struct {
	ID        string      `json:"id"`
	Image     image.Image `json:"-"` // Само изображение не сериализуется
	Filename  string      `json:"filename"`
	Timestamp time.Time   `json:"timestamp"`
	Width     int         `json:"width"`
	Height    int         `json:"height"`
	FilePath  string      `json:"file_path"`
}

// Analysis представляет результат анализа изображения
type Analysis struct {
	ID           string    `json:"id"`
	ScreenshotID string    `json:"screenshot_id"`
	Content      string    `json:"content"`
	Timestamp    time.Time `json:"timestamp"`
	FilePath     string    `json:"file_path"`
	Model        string    `json:"model"`
}

// MouseEvent представляет событие мыши
type MouseEvent struct {
	Type    MouseEventType `json:"type"`
	Button  MouseButton    `json:"button"`
	X       float32        `json:"x"`
	Y       float32        `json:"y"`
	WindowX int32          `json:"window_x"`
	WindowY int32          `json:"window_y"`
	Time    time.Time      `json:"time"`
}

// MouseEventType тип события мыши
type MouseEventType int

const (
	MouseDown MouseEventType = iota
	MouseUp
	MouseMove
	MouseClick
)

// String возвращает строковое представление типа события мыши
func (t MouseEventType) String() string {
	switch t {
	case MouseDown:
		return "MouseDown"
	case MouseUp:
		return "MouseUp"
	case MouseMove:
		return "MouseMove"
	case MouseClick:
		return "MouseClick"
	default:
		return "Unknown"
	}
}

// MouseButton кнопка мыши
type MouseButton int

const (
	MouseButtonPrimary   MouseButton = iota // Левая кнопка
	MouseButtonSecondary                    // Правая кнопка
	MouseButtonTertiary                     // Средняя кнопка (колесико)
)

// KeyboardEvent представляет событие клавиатуры
type KeyboardEvent struct {
	Type      KeyboardEventType `json:"type"`
	Direction ArrowDirection    `json:"direction,omitempty"`
	Time      time.Time         `json:"time"`
}

// KeyboardEventType тип события клавиатуры
type KeyboardEventType int

const (
	KeyboardArrowMove KeyboardEventType = iota // Перемещение стрелками
	KeyboardHotKey                             // Горячая клавиша
)

// String возвращает строковое представление типа события клавиатуры
func (t KeyboardEventType) String() string {
	switch t {
	case KeyboardArrowMove:
		return "ArrowMove"
	case KeyboardHotKey:
		return "HotKey"
	default:
		return "Unknown"
	}
}

// ArrowDirection направление стрелки
type ArrowDirection int

const (
	ArrowUp ArrowDirection = iota
	ArrowDown
	ArrowLeft
	ArrowRight
)

// String возвращает строковое представление направления стрелки
func (d ArrowDirection) String() string {
	switch d {
	case ArrowUp:
		return "Вверх"
	case ArrowDown:
		return "Вниз"
	case ArrowLeft:
		return "Влево"
	case ArrowRight:
		return "Вправо"
	default:
		return "Неизвестно"
	}
}

// NewWindowState создает новое состояние окна с значениями по умолчанию
func NewWindowState() *WindowState {
	return &WindowState{
		X:                100,
		Y:                100,
		Width:            600,
		Height:           400,
		Visible:          false,
		ClickThrough:     false,
		Transparency:     30,
		IsDragging:       false,
		HotKeyRegistered: false,
	}
}

// NewScreenshot создает новый объект скриншота
func NewScreenshot(img image.Image, filename string) *Screenshot {
	bounds := img.Bounds()
	return &Screenshot{
		ID:        generateID(),
		Image:     img,
		Filename:  filename,
		Timestamp: time.Now(),
		Width:     bounds.Dx(),
		Height:    bounds.Dy(),
	}
}

// NewAnalysis создает новый объект анализа
func NewAnalysis(screenshotID, content, model string) *Analysis {
	return &Analysis{
		ID:           generateID(),
		ScreenshotID: screenshotID,
		Content:      content,
		Timestamp:    time.Now(),
		Model:        model,
	}
}

// generateID генерирует уникальный ID
func generateID() string {
	return time.Now().Format("20060102_150405_") +
		string(rune(time.Now().UnixNano()%1000))
}
