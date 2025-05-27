//go:build windows

package main

import (
	"image/color"
	"log"
	"syscall"
	"time"
	"unsafe"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/canvas"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"
)

// Windows API константы
const (
	GWL_EXSTYLE    = ^uintptr(0) - 19 // -20
	WS_EX_LAYERED  = 0x00080000
	WS_EX_TOPMOST  = 0x00000008
	LWA_ALPHA      = 0x00000002
	HWND_TOPMOST   = ^uintptr(0)
	SWP_NOMOVE     = 0x0002
	SWP_NOSIZE     = 0x0001
	SWP_SHOWWINDOW = 0x0040
)

// Windows API функции
var (
	user32                         = syscall.NewLazyDLL("user32.dll")
	procSetWindowLongPtr           = user32.NewProc("SetWindowLongPtrW")
	procGetWindowLongPtr           = user32.NewProc("GetWindowLongPtrW")
	procSetLayeredWindowAttributes = user32.NewProc("SetLayeredWindowAttributes")
	procSetWindowPos               = user32.NewProc("SetWindowPos")
	procFindWindow                 = user32.NewProc("FindWindowW")
	procGetWindowRect              = user32.NewProc("GetWindowRect")
)

// TransparentWindow представляет прозрачное окно
type TransparentWindow struct {
	app     fyne.App
	window  fyne.Window
	hwnd    uintptr
	visible bool

	// Позиция и размер
	currentX int32
	currentY int32
	width    int32
	height   int32

	// Настройки
	transparency uint8 // 0-255

	// Состояние перетаскивания
	isDragging   bool
	dragStartX   float32
	dragStartY   float32
	windowStartX int32
	windowStartY int32
}

// MouseEventHandler обрабатывает события мыши для перемещения
type MouseEventHandler struct {
	widget.BaseWidget
	window *TransparentWindow
}

func (m *MouseEventHandler) CreateRenderer() fyne.WidgetRenderer {
	return &mouseRenderer{handler: m}
}

type mouseRenderer struct {
	handler *MouseEventHandler
}

func (r *mouseRenderer) Layout(size fyne.Size) {
	r.handler.Resize(size)
}

func (r *mouseRenderer) MinSize() fyne.Size {
	return fyne.NewSize(100, 100)
}

func (r *mouseRenderer) Refresh()                     {}
func (r *mouseRenderer) Objects() []fyne.CanvasObject { return []fyne.CanvasObject{} }
func (r *mouseRenderer) Destroy()                     {}

// Обработка событий мыши
func (m *MouseEventHandler) MouseDown(event *desktop.MouseEvent) {
	if event.Button == desktop.MouseButtonPrimary {
		log.Printf("🖱️ Начало перетаскивания в позиции (%.1f, %.1f)", event.Position.X, event.Position.Y)

		m.window.isDragging = true
		m.window.dragStartX = event.Position.X
		m.window.dragStartY = event.Position.Y

		// Сохраняем текущую позицию окна
		if m.window.hwnd != 0 {
			var rect [4]int32
			procGetWindowRect.Call(m.window.hwnd, uintptr(unsafe.Pointer(&rect[0])))
			m.window.windowStartX = rect[0]
			m.window.windowStartY = rect[1]
		}
	}
}

func (m *MouseEventHandler) MouseUp(event *desktop.MouseEvent) {
	if m.window.isDragging {
		log.Println("✅ Перетаскивание завершено")
		m.window.isDragging = false
	}
}

func (m *MouseEventHandler) MouseMoved(event *desktop.MouseEvent) {
	if m.window.isDragging {
		// Вычисляем смещение
		deltaX := int32(event.Position.X - m.window.dragStartX)
		deltaY := int32(event.Position.Y - m.window.dragStartY)

		// Новая позиция окна
		newX := m.window.windowStartX + deltaX
		newY := m.window.windowStartY + deltaY

		log.Printf("🔄 Перемещаем окно в (%d, %d)", newX, newY)

		// Перемещаем окно через Windows API
		if m.window.hwnd != 0 {
			result, _, _ := procSetWindowPos.Call(
				m.window.hwnd,
				0,
				uintptr(newX),
				uintptr(newY),
				0, 0,
				SWP_NOSIZE|SWP_SHOWWINDOW,
			)

			if result != 0 {
				m.window.currentX = newX
				m.window.currentY = newY
			}
		}
	}
}

// NewTransparentWindow создает новое прозрачное окно
func NewTransparentWindow() *TransparentWindow {
	tw := &TransparentWindow{
		transparency: 80, // полупрозрачное
		width:        300,
		height:       200,
		currentX:     100,
		currentY:     100,
	}

	tw.app = app.New()
	tw.window = tw.app.NewWindow("Transparent Overlay")

	// Убираем декорации (аналог frame: false в Electron)
	if decorated, ok := tw.window.(interface{ SetDecorated(bool) }); ok {
		decorated.SetDecorated(false)
	}

	tw.window.Resize(fyne.NewSize(float32(tw.width), float32(tw.height)))
	tw.setupContent()

	return tw
}

// setupContent создает содержимое окна с обработкой мыши
func (tw *TransparentWindow) setupContent() {
	// Полностью прозрачный фон для захвата событий мыши
	bg := canvas.NewRectangle(color.RGBA{R: 0, G: 0, B: 0, A: 1})

	// Видимая рамка для демонстрации
	border := canvas.NewRectangle(color.RGBA{R: 0, G: 0, B: 0, A: 0})
	border.StrokeColor = color.RGBA{R: 0, G: 255, B: 255, A: 200}
	border.StrokeWidth = 2

	// Текст с инструкциями
	label := widget.NewLabel("🪟 Прозрачное окно\n\nПеретащите мышью для перемещения\nПравый клик для закрытия")
	label.Alignment = fyne.TextAlignCenter

	textBg := canvas.NewRectangle(color.RGBA{R: 30, G: 30, B: 30, A: 120})

	// Создаем обработчик событий мыши
	mouseHandler := &MouseEventHandler{window: tw}

	// Компоновка с обработчиком событий поверх всего
	content := container.NewStack(
		bg,                                // Прозрачный фон
		border,                            // Рамка
		container.NewStack(textBg, label), // Текст
		mouseHandler,                      // Обработчик событий поверх всего
	)

	tw.window.SetContent(content)
}

// Show показывает окно и настраивает прозрачность
func (tw *TransparentWindow) Show() {
	tw.window.Show()
	tw.visible = true
	go tw.setupTransparency()
}

// setupTransparency настраивает прозрачность через Windows API
func (tw *TransparentWindow) setupTransparency() {
	time.Sleep(200 * time.Millisecond)

	title, _ := syscall.UTF16PtrFromString("Transparent Overlay")
	hwnd, _, _ := procFindWindow.Call(0, uintptr(unsafe.Pointer(title)))

	if hwnd == 0 {
		log.Println("❌ Окно не найдено")
		return
	}

	tw.hwnd = hwnd
	log.Printf("✅ Найдено окно: %v", hwnd)

	// Настройки стиля
	exStyle, _, _ := procGetWindowLongPtr.Call(hwnd, GWL_EXSTYLE)
	newStyle := exStyle | WS_EX_LAYERED | WS_EX_TOPMOST
	procSetWindowLongPtr.Call(hwnd, GWL_EXSTYLE, newStyle)

	// Устанавливаем прозрачность
	result, _, _ := procSetLayeredWindowAttributes.Call(
		hwnd,
		0,
		uintptr(tw.transparency),
		LWA_ALPHA,
	)

	if result != 0 {
		log.Printf("✨ Прозрачность установлена: %d/255", tw.transparency)
	}

	// Поверх всех окон
	procSetWindowPos.Call(
		hwnd,
		HWND_TOPMOST,
		0, 0, 0, 0,
		SWP_NOMOVE|SWP_NOSIZE|SWP_SHOWWINDOW,
	)

	log.Println("🔝 Окно поверх всех")
}

// RunApp запускает приложение
func (tw *TransparentWindow) RunApp() {
	tw.window.ShowAndRun()
}

func main() {
	log.Println("🚀 Запуск прозрачного окна с перемещением мышью")
	log.Println("📋 Основано на принципах из проекта free-cluely")
	log.Println("🖱️ Управление:")
	log.Println("   ✋ Зажмите левую кнопку мыши и перетащите окно")
	log.Println("   ❌ Закройте окно для выхода")
	log.Println("")

	transparentWindow := NewTransparentWindow()
	transparentWindow.Show()
	transparentWindow.RunApp()
}
