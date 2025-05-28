package models

import (
	"image"
	"sync"
	"time"

	"fyne.io/fyne/v2"
)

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
	ProcessTime  duration  `json:"process_time"`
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

// Для совместимости добавляем алиасы с префиксом
const (
	MouseEventDown  = MouseDown
	MouseEventUp    = MouseUp
	MouseEventMove  = MouseMove
	MouseEventClick = MouseClick
)

// MouseButton кнопка мыши
type MouseButton int

const (
	MouseButtonPrimary   MouseButton = iota // Левая кнопка
	MouseButtonSecondary                    // Правая кнопка
	MouseButtonTertiary                     // Средняя кнопка (колесико)
)

// WindowConfig конфигурация окна (DTO)
type WindowConfig struct {
	Width        int32  `json:"width"`
	Height       int32  `json:"height"`
	X            int32  `json:"x"`
	Y            int32  `json:"y"`
	Transparency uint8  `json:"transparency"`
	Title        string `json:"title"`
	Decorated    bool   `json:"decorated"`
	Topmost      bool   `json:"topmost"`
}

// FyneWindow интерфейс для работы с Fyne окном
type FyneWindow interface {
	Show()
	Hide()
	Close()
	Resize(size fyne.Size)
	SetContent(content fyne.CanvasObject)
	Content() fyne.CanvasObject
}

// duration - кастомный тип для правильной сериализации time.Duration
type duration time.Duration

func (d duration) MarshalJSON() ([]byte, error) {
	return []byte(`"` + time.Duration(d).String() + `"`), nil
}

func (d *duration) UnmarshalJSON(data []byte) error {
	str := string(data[1 : len(data)-1]) // Убираем кавычки
	dur, err := time.ParseDuration(str)
	if err != nil {
		return err
	}
	*d = duration(dur)
	return nil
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
