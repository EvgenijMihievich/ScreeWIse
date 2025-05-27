//go:build windows

package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"
	"sync"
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

	// Константы для захвата экрана
	SRCCOPY        = 0x00CC0020
	CAPTUREBLT     = 0x40000000
	DIB_RGB_COLORS = 0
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
	procGetDC                      = user32.NewProc("GetDC")
	procReleaseDC                  = user32.NewProc("ReleaseDC")

	// GDI32 функции для захвата экрана
	gdi32                      = syscall.NewLazyDLL("gdi32.dll")
	procCreateCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	procCreateCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	procSelectObject           = gdi32.NewProc("SelectObject")
	procBitBlt                 = gdi32.NewProc("BitBlt")
	procDeleteObject           = gdi32.NewProc("DeleteObject")
	procDeleteDC               = gdi32.NewProc("DeleteDC")
	procGetDIBits              = gdi32.NewProc("GetDIBits")
)

// BITMAPINFOHEADER структура для работы с битмапами
type BITMAPINFOHEADER struct {
	BiSize          uint32
	BiWidth         int32
	BiHeight        int32
	BiPlanes        uint16
	BiBitCount      uint16
	BiCompression   uint32
	BiSizeImage     uint32
	BiXPelsPerMeter int32
	BiYPelsPerMeter int32
	BiClrUsed       uint32
	BiClrImportant  uint32
}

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

	// Захваченное изображение
	lastCapturedImage image.Image

	// Мьютекс для предотвращения одновременных захватов экрана
	mutex sync.Mutex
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
	} else if event.Button == desktop.MouseButtonSecondary {
		log.Println("📸 Правый клик - захватываем область экрана")

		// Захватываем область экрана под окном
		_, err := m.window.CaptureScreenArea()
		if err != nil {
			log.Printf("❌ Ошибка захвата экрана: %v", err)
			return
		}

		// Сохраняем захваченное изображение
		if err := m.window.SaveCapturedImage(); err != nil {
			log.Printf("❌ Ошибка сохранения изображения: %v", err)
		} else {
			log.Println("✅ Изображение захвачено и сохранено!")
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
	label := widget.NewLabel("🪟 Прозрачное окно с захватом экрана\n\n🖱️ Левая кнопка: перетащить окно\n📸 Правая кнопка: захватить экран\n❌ Закрыть окно для выхода")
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

// CaptureScreenArea захватывает область экрана под окном
func (tw *TransparentWindow) CaptureScreenArea() (image.Image, error) {
	tw.mutex.Lock()
	defer tw.mutex.Unlock()

	if tw.hwnd == 0 {
		return nil, fmt.Errorf("окно не инициализировано")
	}

	// Получаем координаты окна
	var rect [4]int32
	ret, _, _ := procGetWindowRect.Call(tw.hwnd, uintptr(unsafe.Pointer(&rect[0])))
	if ret == 0 {
		return nil, fmt.Errorf("не удалось получить размеры окна")
	}

	x := rect[0]
	y := rect[1]
	width := rect[2] - rect[0]
	height := rect[3] - rect[1]

	// Базовые проверки размеров
	if width <= 0 || height <= 0 {
		return nil, fmt.Errorf("некорректные размеры области: %dx%d", width, height)
	}

	log.Printf("📱 Захватываем область: x=%d, y=%d, width=%d, height=%d", x, y, width, height)

	// Сначала пробуем основной метод
	var lastErr error
	for attempt := 1; attempt <= 2; attempt++ {
		if attempt > 1 {
			log.Printf("🔄 Попытка %d/2 основного захвата экрана", attempt)
			time.Sleep(100 * time.Millisecond)
		}

		img, err := tw.captureScreenAreaInternal(x, y, width, height)
		if err == nil {
			tw.lastCapturedImage = img
			log.Println("✅ Область экрана успешно захвачена основным методом")
			return img, nil
		}

		lastErr = err
		log.Printf("⚠️ Попытка %d основного метода неудачна: %v", attempt, err)
	}

	// Если основной метод не сработал, пробуем альтернативный
	log.Println("🔄 Пробуем альтернативный метод захвата...")
	img, err := tw.captureScreenSimple(x, y, width, height)
	if err == nil {
		tw.lastCapturedImage = img
		log.Println("✅ Альтернативный метод захвата сработал")
		return img, nil
	}

	// Если и альтернативный метод не сработал
	return nil, fmt.Errorf("не удалось захватить экран основным методом (%v) и альтернативным (%v)", lastErr, err)
}

// captureScreenAreaInternal - внутренняя функция захвата с улучшенным управлением ресурсами
func (tw *TransparentWindow) captureScreenAreaInternal(x, y, width, height int32) (image.Image, error) {
	log.Printf("🔧 Начинаем захват: x=%d, y=%d, w=%d, h=%d", x, y, width, height)

	// Получаем контекст экрана
	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("не удалось получить контекст экрана")
	}
	defer procReleaseDC.Call(0, hdcScreen)
	log.Printf("✅ Получен контекст экрана: %v", hdcScreen)

	// Создаем совместимый контекст устройства
	hdcMem, _, _ := procCreateCompatibleDC.Call(hdcScreen)
	if hdcMem == 0 {
		return nil, fmt.Errorf("не удалось создать совместимый контекст")
	}
	defer procDeleteDC.Call(hdcMem)
	log.Printf("✅ Создан совместимый контекст: %v", hdcMem)

	// Создаем совместимый битмап
	hBitmap, _, _ := procCreateCompatibleBitmap.Call(hdcScreen, uintptr(width), uintptr(height))
	if hBitmap == 0 {
		return nil, fmt.Errorf("не удалось создать битмап")
	}
	defer procDeleteObject.Call(hBitmap)
	log.Printf("✅ Создан битмап: %v размером %dx%d", hBitmap, width, height)

	// Выбираем битмап в контекст памяти
	oldBitmap, _, _ := procSelectObject.Call(hdcMem, hBitmap)
	defer func() {
		if oldBitmap != 0 {
			procSelectObject.Call(hdcMem, oldBitmap)
		}
	}()
	log.Printf("✅ Битмап выбран в контекст, старый объект: %v", oldBitmap)

	// Копируем область экрана в битмап
	ret, _, _ := procBitBlt.Call(
		hdcMem,
		0, 0,
		uintptr(width), uintptr(height),
		hdcScreen,
		uintptr(x), uintptr(y),
		SRCCOPY,
	)

	if ret == 0 {
		return nil, fmt.Errorf("BitBlt не удался")
	}
	log.Printf("✅ BitBlt выполнен успешно: %v", ret)

	// Небольшая задержка для завершения операции
	time.Sleep(50 * time.Millisecond)

	// Конвертируем битмап в Go image
	img, err := tw.bitmapToImage(hBitmap, int(width), int(height))
	if err != nil {
		return nil, fmt.Errorf("не удалось конвертировать битмап: %v", err)
	}

	return img, nil
}

// captureScreenSimple - упрощенная альтернативная функция захвата экрана
func (tw *TransparentWindow) captureScreenSimple(x, y, width, height int32) (image.Image, error) {
	log.Printf("🔧 Альтернативный захват: x=%d, y=%d, w=%d, h=%d", x, y, width, height)

	// Получаем контекст экрана
	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("не удалось получить DC экрана")
	}
	defer procReleaseDC.Call(0, hdcScreen)

	// Добавляем функцию GetPixel из GDI32
	procGetPixel := gdi32.NewProc("GetPixel")

	// Создаем изображение
	img := image.NewRGBA(image.Rect(0, 0, int(width), int(height)))

	// Уменьшаем частоту сэмплирования для больших изображений (каждый 4-й пиксель)
	step := 1
	if width > 800 || height > 600 {
		step = 4
		log.Printf("🔧 Используем сэмплирование каждый %d-й пиксель для ускорения", step)
	}

	pixelsProcessed := 0
	for py := int32(0); py < height; py += int32(step) {
		for px := int32(0); px < width; px += int32(step) {
			// Получаем цвет пикселя с экрана
			colorRef, _, _ := procGetPixel.Call(hdcScreen, uintptr(x+px), uintptr(y+py))

			// Извлекаем RGB компоненты из COLORREF (формат 0x00BBGGRR)
			r := uint8(colorRef & 0xFF)
			g := uint8((colorRef >> 8) & 0xFF)
			b := uint8((colorRef >> 16) & 0xFF)

			// Заполняем область пикселей (если используется сэмплирование)
			for dy := int32(0); dy < int32(step) && py+dy < height; dy++ {
				for dx := int32(0); dx < int32(step) && px+dx < width; dx++ {
					img.Set(int(px+dx), int(py+dy), color.RGBA{R: r, G: g, B: b, A: 255})
					pixelsProcessed++
				}
			}
		}

		// Прогресс для больших изображений
		if py%100 == 0 && py > 0 {
			progress := float64(py) / float64(height) * 100
			log.Printf("🔄 Прогресс альтернативного захвата: %.1f%%", progress)
		}
	}

	log.Printf("✅ Альтернативный захват завершен: %dx%d, обработано пикселей: %d", width, height, pixelsProcessed)
	return img, nil
}

// bitmapToImage конвертирует Windows HBITMAP в Go image.Image
func (tw *TransparentWindow) bitmapToImage(hBitmap uintptr, width, height int) (image.Image, error) {
	// Проверяем входные параметры
	if hBitmap == 0 {
		return nil, fmt.Errorf("некорректный хендл битмапа")
	}
	if width <= 0 || height <= 0 || width > 4096 || height > 4096 {
		return nil, fmt.Errorf("некорректные размеры: %dx%d", width, height)
	}

	// Получаем DC экрана
	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("не удалось получить контекст экрана")
	}
	defer procReleaseDC.Call(0, hdcScreen)

	// Простая структура BITMAPINFO для 24-битного RGB (проще чем 32-битный)
	type BITMAPINFO struct {
		BmiHeader BITMAPINFOHEADER
		BmiColors [1]uint32 // Не используется для RGB, но нужно для структуры
	}

	// Сначала пробуем с 24-битным форматом (проще и надежнее)
	bi := BITMAPINFO{
		BmiHeader: BITMAPINFOHEADER{
			BiSize:        uint32(unsafe.Sizeof(BITMAPINFOHEADER{})),
			BiWidth:       int32(width),
			BiHeight:      -int32(height), // Отрицательное значение для top-down битмапа
			BiPlanes:      1,
			BiBitCount:    24, // 24 бита вместо 32
			BiCompression: 0,  // BI_RGB
		},
	}

	// Вычисляем размер буфера (24 бита = 3 байта на пиксель)
	stride := ((width*3 + 3) / 4) * 4 // Выравнивание по 4 байта
	bufferSize := stride * height
	if bufferSize <= 0 || bufferSize > 50*1024*1024 { // Максимум 50MB
		return nil, fmt.Errorf("слишком большой размер буфера: %d байт", bufferSize)
	}

	log.Printf("🔧 Попытка GetDIBits: 24-бит, размер=%dx%d, stride=%d, буфер=%d", width, height, stride, bufferSize)

	// Создаем буфер для пикселей
	pixels := make([]byte, bufferSize)

	// Извлекаем пиксели из битмапа (24-битный формат)
	ret, _, _ := procGetDIBits.Call(
		hdcScreen,
		hBitmap,
		0,                                   // Начальная строка
		uintptr(height),                     // Количество строк
		uintptr(unsafe.Pointer(&pixels[0])), // Буфер для данных
		uintptr(unsafe.Pointer(&bi)),        // BITMAPINFO
		DIB_RGB_COLORS,                      // Формат цвета
	)

	if ret == 0 {
		log.Printf("⚠️ 24-битный GetDIBits не сработал, пробуем 32-битный...")

		// Если 24-битный не сработал, пробуем 32-битный
		bi.BmiHeader.BiBitCount = 32
		bufferSize32 := width * height * 4
		pixels32 := make([]byte, bufferSize32)

		ret, _, _ = procGetDIBits.Call(
			hdcScreen,
			hBitmap,
			0,
			uintptr(height),
			uintptr(unsafe.Pointer(&pixels32[0])),
			uintptr(unsafe.Pointer(&bi)),
			DIB_RGB_COLORS,
		)

		if ret == 0 {
			return nil, fmt.Errorf("GetDIBits не сработал ни с 24-битным, ни с 32-битным форматом")
		}

		log.Printf("🔧 32-битный GetDIBits результат: %d, размер буфера: %d", ret, len(pixels32))
		return tw.convertPixels32(pixels32, width, height)
	}

	log.Printf("🔧 24-битный GetDIBits результат: %d, размер буфера: %d", ret, len(pixels))
	return tw.convertPixels24(pixels, width, height, stride)
}

// convertPixels24 конвертирует 24-битные пиксели в Go image
func (tw *TransparentWindow) convertPixels24(pixels []byte, width, height, stride int) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			offset := y*stride + x*3
			if offset+2 < len(pixels) {
				b := pixels[offset]
				g := pixels[offset+1]
				r := pixels[offset+2]
				img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
			}
		}
	}

	log.Printf("🎨 24-битное изображение конвертировано: %dx%d", width, height)
	return img, nil
}

// convertPixels32 конвертирует 32-битные пиксели в Go image
func (tw *TransparentWindow) convertPixels32(pixels []byte, width, height int) (image.Image, error) {
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	pixelIndex := 0
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if pixelIndex+3 < len(pixels) {
				b := pixels[pixelIndex]
				g := pixels[pixelIndex+1]
				r := pixels[pixelIndex+2]
				a := pixels[pixelIndex+3]

				if a == 0 {
					a = 255
				}

				img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: a})
			}
			pixelIndex += 4
		}
	}

	log.Printf("🎨 32-битное изображение конвертировано: %dx%d, обработано пикселей: %d", width, height, pixelIndex/4)
	return img, nil
}

// SaveCapturedImage сохраняет захваченное изображение в файл
func (tw *TransparentWindow) SaveCapturedImage() error {
	if tw.lastCapturedImage == nil {
		return fmt.Errorf("нет захваченного изображения для сохранения")
	}

	// Создаем имя файла с временной меткой
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	filename := fmt.Sprintf("screenshot_%s.png", timestamp)

	// Создаем папку для скриншотов, если её нет
	screenshotDir := "screenshots"
	if err := os.MkdirAll(screenshotDir, 0755); err != nil {
		return fmt.Errorf("не удалось создать папку для скриншотов: %v", err)
	}

	filepath := filepath.Join(screenshotDir, filename)

	// Создаем файл
	file, err := os.Create(filepath)
	if err != nil {
		return fmt.Errorf("не удалось создать файл: %v", err)
	}
	defer file.Close()

	// Сохраняем изображение в формате PNG
	if err := png.Encode(file, tw.lastCapturedImage); err != nil {
		return fmt.Errorf("не удалось сохранить изображение: %v", err)
	}

	log.Printf("💾 Изображение сохранено: %s", filepath)
	return nil
}

func main() {
	log.Println("🚀 Запуск прозрачного окна с захватом экрана")
	log.Println("📋 Основано на принципах из проекта free-cluely")
	log.Println("🖱️ Управление:")
	log.Println("   ✋ Зажмите левую кнопку мыши и перетащите окно")
	log.Println("   📸 Правый клик для захвата области экрана под окном")
	log.Println("   💾 Скриншоты сохраняются в папку ./screenshots/")
	log.Println("   ❌ Закройте окно для выхода")
	log.Println("")

	transparentWindow := NewTransparentWindow()
	transparentWindow.Show()
	transparentWindow.RunApp()
}
