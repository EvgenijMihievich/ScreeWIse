//go:build windows

package main

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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
	GWL_EXSTYLE       = ^uintptr(0) - 19 // -20
	WS_EX_LAYERED     = 0x00080000
	WS_EX_TOPMOST     = 0x00000008
	WS_EX_TRANSPARENT = 0x00000020 // Окно прозрачно для кликов
	LWA_ALPHA         = 0x00000002
	HWND_TOPMOST      = ^uintptr(0)
	SWP_NOMOVE        = 0x0002
	SWP_NOSIZE        = 0x0001
	SWP_SHOWWINDOW    = 0x0040

	// Константы для захвата экрана
	SRCCOPY        = 0x00CC0020
	CAPTUREBLT     = 0x40000000
	DIB_RGB_COLORS = 0

	// Константы для горячих клавиш
	MOD_ALT     = 0x0001
	MOD_CONTROL = 0x0002
	MOD_SHIFT   = 0x0004
	VK_F12      = 0x7B
	WM_HOTKEY   = 0x0312

	// Виртуальные коды клавиш для GetAsyncKeyState
	VK_CONTROL  = 0x11
	VK_MENU     = 0x12 // Alt
	VK_LCONTROL = 0xA2
	VK_RCONTROL = 0xA3
	VK_LMENU    = 0xA4 // Left Alt
	VK_RMENU    = 0xA5 // Right Alt
)

// GigaChat API константы
const (
	GIGACHAT_TOKEN_URL = "https://ngw.devices.sberbank.ru:9443/api/v2/oauth"
	GIGACHAT_BASE_URL  = "https://gigachat.devices.sberbank.ru/api/v1"
	GIGACHAT_FILES_URL = "https://gigachat.devices.sberbank.ru/api/v1/files"
	CLIENT_ID          = "9c9bf947-49ef-478f-bbf9-fce06e59e87e"
	SCOPE              = "GIGACHAT_API_PERS"
	AUTHORIZATION_KEY  = "OWM5YmY5NDctNDllZi00NzhmLWJiZjktZmNlMDZlNTllODdlOjQ5M2UwZGFkLTU4MTctNDY2Yy1hODlkLTIwMDY3NzYwMGExZQ=="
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
	procRegisterHotKey             = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey           = user32.NewProc("UnregisterHotKey")
	procGetMessage                 = user32.NewProc("GetMessageW")
	procTranslateMessage           = user32.NewProc("TranslateMessage")
	procDispatchMessage            = user32.NewProc("DispatchMessageW")
	procGetAsyncKeyState           = user32.NewProc("GetAsyncKeyState")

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
	transparency     uint8 // 0-255
	clickThrough     bool  // Прозрачность для кликов
	hotKeyRegistered bool  // Зарегистрирована ли горячая клавиша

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

	// GigaChat клиент
	gigaChatClient *GigaChatClient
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
		log.Println("📸 Правый клик - захватываем область экрана и отправляем в GigaChat")

		// Захватываем область экрана под окном
		capturedImage, err := m.window.CaptureScreenArea()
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

		// Отправляем изображение в GigaChat для анализа в отдельной горутине
		go func() {
			log.Println("🚀 Запускаем анализ изображения в GigaChat...")

			analysis, err := m.window.gigaChatClient.analyzeImage(capturedImage)
			if err != nil {
				log.Printf("❌ Ошибка анализа в GigaChat: %v", err)
				return
			}

			// Сохраняем анализ в файл
			if err := m.window.SaveAnalysisResult(analysis); err != nil {
				log.Printf("❌ Ошибка сохранения анализа: %v", err)
			} else {
				log.Println("🎯 Анализ от GigaChat сохранен!")
			}

			// Выводим анализ в консоль
			log.Println("📝 === АНАЛИЗ ОТ GIGACHAT ===")
			log.Println(analysis)
			log.Println("📝 === КОНЕЦ АНАЛИЗА ===")
		}()
	} else if event.Button == desktop.MouseButtonTertiary {
		log.Println("🔄 Средний клик - переключаем режим click-through")
		m.window.ToggleClickThrough()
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
		transparency:   30,  // Делаем почти невидимым (было 80)
		width:          600, // Увеличиваем ширину
		height:         400, // Увеличиваем высоту
		currentX:       100,
		currentY:       100,
		gigaChatClient: NewGigaChatClient(), // Инициализируем GigaChat клиент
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
	border.StrokeColor = color.RGBA{R: 0, G: 255, B: 255, A: 50}
	border.StrokeWidth = 1

	// Текст с инструкциями
	label := widget.NewLabel("🪟 Прозрачное окно с захватом экрана + GigaChat\n\n🖱️ Левая кнопка: перетащить окно\n📸 Правая кнопка: захватить экран + анализ изображения GigaChat\n🔄 Средняя кнопка: переключить click-through\n⌨️ Ctrl+Alt+F12: вернуться к управлению\n💾 Скриншоты: ./screenshots/\n📄 Анализы: ./analysis/\n❌ Закрыть окно для выхода")
	label.Alignment = fyne.TextAlignCenter

	textBg := canvas.NewRectangle(color.RGBA{R: 30, G: 30, B: 30, A: 40})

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
	newStyle := exStyle | WS_EX_LAYERED | WS_EX_TOPMOST // Убираем WS_EX_TRANSPARENT по умолчанию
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

// ToggleClickThrough переключает режим прозрачности для кликов
func (tw *TransparentWindow) ToggleClickThrough() {
	if tw.hwnd == 0 {
		log.Println("❌ Окно не инициализировано")
		return
	}

	tw.clickThrough = !tw.clickThrough

	// Получаем текущий стиль
	exStyle, _, _ := procGetWindowLongPtr.Call(tw.hwnd, GWL_EXSTYLE)

	var newStyle uintptr
	if tw.clickThrough {
		// Включаем прозрачность для кликов
		newStyle = exStyle | WS_EX_LAYERED | WS_EX_TOPMOST | WS_EX_TRANSPARENT
		log.Println("🔓 Режим click-through ВКЛЮЧЕН - клики проходят сквозь окно")
		log.Println("⌨️  Нажмите Ctrl+Alt+F12 чтобы вернуться к управлению окном")

		// Запускаем простой мониторинг клавиш
		if !tw.hotKeyRegistered {
			tw.hotKeyRegistered = true
			go tw.monitorHotKeys()
		}
	} else {
		// Отключаем прозрачность для кликов
		newStyle = (exStyle | WS_EX_LAYERED | WS_EX_TOPMOST) &^ WS_EX_TRANSPARENT
		log.Println("🔒 Режим click-through ОТКЛЮЧЕН - можно взаимодействовать с окном")

		// Останавливаем мониторинг клавиш
		tw.hotKeyRegistered = false
	}

	// Применяем новый стиль
	procSetWindowLongPtr.Call(tw.hwnd, GWL_EXSTYLE, newStyle)

	// Обновляем прозрачность
	procSetLayeredWindowAttributes.Call(
		tw.hwnd,
		0,
		uintptr(tw.transparency),
		LWA_ALPHA,
	)
}

// monitorHotKeys прослушивает горячие клавиши в отдельной горутине
func (tw *TransparentWindow) monitorHotKeys() {
	log.Println("🎧 Запущено прослушивание горячих клавиш Ctrl+Alt+F12...")

	for tw.hotKeyRegistered {
		// Проверяем состояние клавиш каждые 100ms
		time.Sleep(100 * time.Millisecond)

		// Проверяем Ctrl (любой)
		ctrlPressed := false
		if state, _, _ := procGetAsyncKeyState.Call(VK_CONTROL); state&0x8000 != 0 {
			ctrlPressed = true
		}
		if state, _, _ := procGetAsyncKeyState.Call(VK_LCONTROL); state&0x8000 != 0 {
			ctrlPressed = true
		}
		if state, _, _ := procGetAsyncKeyState.Call(VK_RCONTROL); state&0x8000 != 0 {
			ctrlPressed = true
		}

		// Проверяем Alt (любой)
		altPressed := false
		if state, _, _ := procGetAsyncKeyState.Call(VK_MENU); state&0x8000 != 0 {
			altPressed = true
		}
		if state, _, _ := procGetAsyncKeyState.Call(VK_LMENU); state&0x8000 != 0 {
			altPressed = true
		}
		if state, _, _ := procGetAsyncKeyState.Call(VK_RMENU); state&0x8000 != 0 {
			altPressed = true
		}

		// Проверяем F12
		f12Pressed := false
		if state, _, _ := procGetAsyncKeyState.Call(VK_F12); state&0x8000 != 0 {
			f12Pressed = true
		}

		// Если все три клавиши нажаты
		if ctrlPressed && altPressed && f12Pressed {
			log.Println("🔥 Обнаружена комбинация Ctrl+Alt+F12!")
			tw.ToggleClickThrough() // Переключаем обратно

			// Ждем пока клавиши отпустят, чтобы избежать повторных срабатываний
			for {
				time.Sleep(50 * time.Millisecond)
				ctrl, _, _ := procGetAsyncKeyState.Call(VK_CONTROL)
				alt, _, _ := procGetAsyncKeyState.Call(VK_MENU)
				f12, _, _ := procGetAsyncKeyState.Call(VK_F12)

				if ctrl&0x8000 == 0 && alt&0x8000 == 0 && f12&0x8000 == 0 {
					break // Все клавиши отпущены
				}
			}
			break
		}
	}

	log.Println("🎧 Прослушивание горячих клавиш завершено")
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

	// Используем простой и надежный метод захвата всего экрана
	img, err := tw.captureFullScreen()
	if err != nil {
		return nil, fmt.Errorf("не удалось захватить экран: %v", err)
	}

	// Обрезаем нужную область из полного скриншота
	croppedImg := tw.cropImage(img, int(x), int(y), int(width), int(height))

	tw.lastCapturedImage = croppedImg
	log.Printf("✅ Область экрана успешно захвачена и обрезана: %dx%d", width, height)
	return croppedImg, nil
}

// captureFullScreen захватывает весь экран простым и надежным способом
func (tw *TransparentWindow) captureFullScreen() (image.Image, error) {
	log.Printf("🔧 Захватываем весь экран через PowerShell")

	// Создаем временный файл для скриншота
	tempDir := os.TempDir()
	tempFile := filepath.Join(tempDir, fmt.Sprintf("screenshot_%d.png", time.Now().UnixNano()))

	// PowerShell команда для захвата экрана
	psScript := fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$bounds = [System.Windows.Forms.Screen]::PrimaryScreen.Bounds
$bitmap = New-Object System.Drawing.Bitmap $bounds.Width, $bounds.Height
$graphics = [System.Drawing.Graphics]::FromImage($bitmap)
$graphics.CopyFromScreen($bounds.Location, [System.Drawing.Point]::Empty, $bounds.Size)
$bitmap.Save('%s', [System.Drawing.Imaging.ImageFormat]::Png)
$graphics.Dispose()
$bitmap.Dispose()
`, tempFile)

	// Выполняем PowerShell команду
	cmd := exec.Command("powershell", "-Command", psScript)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("не удалось выполнить PowerShell команду: %v, output: %s", err, string(output))
	}

	// Проверяем что файл создался
	if _, err := os.Stat(tempFile); os.IsNotExist(err) {
		return nil, fmt.Errorf("файл скриншота не был создан: %s", tempFile)
	}

	// Читаем изображение из файла
	file, err := os.Open(tempFile)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть файл скриншота: %v", err)
	}
	defer file.Close()
	defer os.Remove(tempFile) // Удаляем временный файл

	img, err := png.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("не удалось декодировать PNG: %v", err)
	}

	log.Printf("✅ Полный экран захвачен через PowerShell: %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	return img, nil
}

// cropImage обрезает изображение до указанной области
func (tw *TransparentWindow) cropImage(src image.Image, x, y, width, height int) image.Image {
	log.Printf("✂️ Обрезаем изображение: x=%d, y=%d, w=%d, h=%d", x, y, width, height)

	bounds := src.Bounds()
	srcWidth := bounds.Dx()
	srcHeight := bounds.Dy()

	// Проверяем границы
	if x < 0 {
		x = 0
	}
	if y < 0 {
		y = 0
	}
	if x+width > srcWidth {
		width = srcWidth - x
	}
	if y+height > srcHeight {
		height = srcHeight - y
	}

	// Создаем новое изображение
	dst := image.NewRGBA(image.Rect(0, 0, width, height))

	// Копируем пиксели
	for dy := 0; dy < height; dy++ {
		for dx := 0; dx < width; dx++ {
			srcX := x + dx
			srcY := y + dy
			if srcX < srcWidth && srcY < srcHeight {
				dst.Set(dx, dy, src.At(srcX, srcY))
			}
		}
	}

	log.Printf("✅ Изображение обрезано: %dx%d", width, height)
	return dst
}

// simpleBitmapToImage - упрощенная и быстрая конвертация битмапа
func (tw *TransparentWindow) simpleBitmapToImage(hBitmap uintptr, width, height int) (image.Image, error) {
	// Проверяем входные параметры
	if hBitmap == 0 {
		return nil, fmt.Errorf("некорректный хендл битмапа")
	}
	if width <= 0 || height <= 0 || width > 2048 || height > 2048 {
		return nil, fmt.Errorf("некорректные размеры: %dx%d", width, height)
	}

	// Получаем DC экрана
	hdcScreen, _, _ := procGetDC.Call(0)
	if hdcScreen == 0 {
		return nil, fmt.Errorf("не удалось получить контекст экрана")
	}
	defer procReleaseDC.Call(0, hdcScreen)

	// Простая структура BITMAPINFO для 24-битного формата (быстрее)
	type BITMAPINFO struct {
		BmiHeader BITMAPINFOHEADER
		BmiColors [1]uint32
	}

	bi := BITMAPINFO{
		BmiHeader: BITMAPINFOHEADER{
			BiSize:        uint32(unsafe.Sizeof(BITMAPINFOHEADER{})),
			BiWidth:       int32(width),
			BiHeight:      -int32(height), // Отрицательное значение для top-down битмапа
			BiPlanes:      1,
			BiBitCount:    24, // 24 бита для RGB (быстрее чем 32)
			BiCompression: 0,  // BI_RGB
		},
	}

	// Вычисляем размер буфера (24 бита = 3 байта на пиксель, выровнено по 4 байта)
	rowSize := ((width*3 + 3) / 4) * 4 // Выравнивание строки по 4 байта
	bufferSize := rowSize * height

	if bufferSize <= 0 || bufferSize > 50*1024*1024 { // Максимум 50MB
		return nil, fmt.Errorf("слишком большой размер буфера: %d байт", bufferSize)
	}

	log.Printf("🔧 GetDIBits: 24-бит, размер=%dx%d, буфер=%d байт", width, height, bufferSize)

	// Создаем буфер для пикселей
	pixels := make([]byte, bufferSize)

	// Извлекаем пиксели из битмапа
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
		// Если 24-битный формат не сработал, пробуем 32-битный
		log.Printf("⚠️ 24-битный формат не сработал, пробуем 32-битный...")

		// Переконфигурируем для 32-битного формата
		bi.BmiHeader.BiBitCount = 32
		bufferSize32 := width * height * 4 // 32 бита = 4 байта на пиксель

		if bufferSize32 > 100*1024*1024 { // Максимум 100MB
			return nil, fmt.Errorf("слишком большой размер буфера для 32-бит: %d байт", bufferSize32)
		}

		pixels32 := make([]byte, bufferSize32)

		ret32, _, _ := procGetDIBits.Call(
			hdcScreen,
			hBitmap,
			0,
			uintptr(height),
			uintptr(unsafe.Pointer(&pixels32[0])),
			uintptr(unsafe.Pointer(&bi)),
			DIB_RGB_COLORS,
		)

		if ret32 == 0 {
			return nil, fmt.Errorf("GetDIBits не сработал ни для 24-битного, ни для 32-битного формата")
		}

		log.Printf("✅ GetDIBits 32-бит результат: %d, размер буфера: %d", ret32, len(pixels32))

		// Конвертируем пиксели из BGRA в RGBA
		img := image.NewRGBA(image.Rect(0, 0, width, height))

		pixelIndex := 0
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				if pixelIndex+3 < len(pixels32) {
					b := pixels32[pixelIndex]
					g := pixels32[pixelIndex+1]
					r := pixels32[pixelIndex+2]
					a := pixels32[pixelIndex+3]

					if a == 0 {
						a = 255
					}

					img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: a})
				}
				pixelIndex += 4
			}
		}

		log.Printf("🎨 32-битное изображение конвертировано: %dx%d", width, height)
		return img, nil
	}

	log.Printf("✅ GetDIBits результат: %d, размер буфера: %d", ret, len(pixels))

	// Конвертируем пиксели из BGR в RGB
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	for y := 0; y < height; y++ {
		rowOffset := y * rowSize
		for x := 0; x < width; x++ {
			pixelOffset := rowOffset + x*3
			if pixelOffset+2 < len(pixels) {
				b := pixels[pixelOffset]
				g := pixels[pixelOffset+1]
				r := pixels[pixelOffset+2]

				img.Set(x, y, color.RGBA{R: r, G: g, B: b, A: 255})
			}
		}
	}

	log.Printf("🎨 24-битное изображение конвертировано: %dx%d", width, height)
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

// SaveAnalysisResult сохраняет результат анализа от GigaChat в текстовый файл
func (tw *TransparentWindow) SaveAnalysisResult(analysis string) error {
	// Создаем имя файла с временной меткой
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	filename := fmt.Sprintf("analysis_%s.txt", timestamp)

	// Создаем папку для анализов, если её нет
	analysisDir := "analysis"
	if err := os.MkdirAll(analysisDir, 0755); err != nil {
		return fmt.Errorf("не удалось создать папку для анализов: %v", err)
	}

	filepath := filepath.Join(analysisDir, filename)

	// Создаем файл
	file, err := os.Create(filepath)
	if err != nil {
		return fmt.Errorf("не удалось создать файл: %v", err)
	}
	defer file.Close()

	// Записываем анализ в файл
	header := fmt.Sprintf("=== АНАЛИЗ ИЗОБРАЖЕНИЯ ОТ GIGACHAT ===\nВремя: %s\n\n",
		time.Now().Format("2006-01-02 15:04:05"))

	if _, err := file.WriteString(header + analysis); err != nil {
		return fmt.Errorf("не удалось записать анализ: %v", err)
	}

	log.Printf("📄 Анализ сохранен: %s", filepath)
	return nil
}

// Структуры для GigaChat API
type TokenRequest struct {
	Scope string `json:"scope"`
}

type TokenResponse struct {
	AccessToken string `json:"access_token"`
	ExpiresAt   int64  `json:"expires_at"`
}

// FileUploadResponse структура ответа при загрузке файла
type FileUploadResponse struct {
	ID       string `json:"id"`
	Object   string `json:"object"`
	Bytes    int    `json:"bytes"`
	Created  int64  `json:"created_at"`
	Filename string `json:"filename"`
	Purpose  string `json:"purpose"`
}

// ChatMessage структура для сообщений в чате с поддержкой файлов
type ChatMessage struct {
	Role        string   `json:"role"`
	Content     string   `json:"content"`
	Attachments []string `json:"attachments,omitempty"`
}

type ChatRequest struct {
	Model    string        `json:"model"`
	Messages []ChatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
}

type ChatChoice struct {
	Message      ChatMessage `json:"message"`
	Index        int         `json:"index"`
	FinishReason string      `json:"finish_reason"`
}

type ChatResponse struct {
	Choices []ChatChoice `json:"choices"`
	Created int64        `json:"created"`
	Model   string       `json:"model"`
	Object  string       `json:"object"`
}

// GigaChat клиент
type GigaChatClient struct {
	httpClient   *http.Client
	accessToken  string
	tokenExpires int64
	mutex        sync.Mutex
}

// generateUUID4 генерирует UUID версии 4 для заголовка RqUID
func generateUUID4() string {
	uuid := make([]byte, 16)
	_, err := rand.Read(uuid)
	if err != nil {
		// Fallback на время, если crypto/rand недоступен
		timestamp := time.Now().UnixNano()
		return fmt.Sprintf("%x-%x-%x-%x-%x",
			timestamp&0xffffffff,
			(timestamp>>32)&0xffff,
			((timestamp>>48)&0x0fff)|0x4000,
			((timestamp>>60)&0x3fff)|0x8000,
			timestamp&0xffffffffffff)
	}

	// Устанавливаем версию (4) и вариант согласно RFC 4122
	uuid[6] = (uuid[6] & 0x0f) | 0x40 // Версия 4
	uuid[8] = (uuid[8] & 0x3f) | 0x80 // Вариант 10

	return fmt.Sprintf("%x-%x-%x-%x-%x",
		uuid[0:4], uuid[4:6], uuid[6:8], uuid[8:10], uuid[10:16])
}

// NewGigaChatClient создает новый клиент для GigaChat API
func NewGigaChatClient() *GigaChatClient {
	// Создаем HTTP клиент с настройкой для работы с российскими сертификатами
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: true, // Игнорируем проверку сертификатов для GigaChat API
		},
	}

	return &GigaChatClient{
		httpClient: &http.Client{
			Timeout:   15 * time.Second, // Уменьшаем таймаут с 30 до 15 секунд
			Transport: tr,
		},
	}
}

// getAccessToken получает токен доступа для GigaChat API
func (gc *GigaChatClient) getAccessToken() error {
	gc.mutex.Lock()
	defer gc.mutex.Unlock()

	// Проверяем, не истек ли текущий токен
	if gc.accessToken != "" && time.Now().Unix() < gc.tokenExpires-60 {
		return nil // Токен еще действителен
	}

	log.Println("🔑 Получаем новый токен доступа для GigaChat...")

	// Подготавливаем данные для запроса в формате form-urlencoded
	data := fmt.Sprintf("scope=%s", SCOPE)

	log.Printf("📤 Отправляем запрос токена: %s", data)

	// Создаем HTTP запрос
	req, err := http.NewRequest("POST", GIGACHAT_TOKEN_URL, strings.NewReader(data))
	if err != nil {
		log.Printf("❌ Ошибка создания запроса: %v", err)
		return fmt.Errorf("ошибка создания запроса: %v", err)
	}

	// Устанавливаем заголовки
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("RqUID", generateUUID4())
	req.Header.Set("Authorization", "Basic "+AUTHORIZATION_KEY)

	log.Printf("🌐 URL: %s", req.URL.String())
	log.Printf("📋 Заголовки: Content-Type=%s, Authorization=Basic %s...",
		req.Header.Get("Content-Type"), AUTHORIZATION_KEY[:20])

	// Выполняем запрос с таймаутом
	log.Println("⏳ Отправляем запрос токена...")
	resp, err := gc.httpClient.Do(req)
	if err != nil {
		log.Printf("❌ Ошибка выполнения запроса токена: %v", err)
		return fmt.Errorf("ошибка выполнения запроса: %v", err)
	}
	defer resp.Body.Close()

	// Читаем ответ
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("❌ Ошибка чтения ответа токена: %v", err)
		return fmt.Errorf("ошибка чтения ответа: %v", err)
	}

	log.Printf("📥 Статус ответа: %d", resp.StatusCode)
	log.Printf("📥 Тело ответа: %s", string(body))

	if resp.StatusCode != http.StatusOK {
		// Детальная обработка различных ошибок
		switch resp.StatusCode {
		case 400:
			log.Printf("❌ Ошибка 400 - неверные параметры запроса")
			return fmt.Errorf("ошибка 400 - неверные параметры запроса: %s", string(body))
		case 401:
			log.Printf("❌ Ошибка 401 - неверная авторизация")
			return fmt.Errorf("ошибка 401 - неверная авторизация: %s", string(body))
		case 403:
			log.Printf("❌ Ошибка 403 - доступ запрещен")
			return fmt.Errorf("ошибка 403 - доступ запрещен. Возможно, неверный ключ авторизации или scope: %s", string(body))
		case 429:
			log.Printf("❌ Ошибка 429 - превышен лимит запросов")
			return fmt.Errorf("ошибка 429 - превышен лимит запросов: %s", string(body))
		default:
			log.Printf("❌ Ошибка %d - неизвестная ошибка", resp.StatusCode)
			return fmt.Errorf("ошибка получения токена: %d - %s", resp.StatusCode, string(body))
		}
	}

	// Парсим ответ
	var tokenResp TokenResponse
	if err := json.Unmarshal(body, &tokenResp); err != nil {
		log.Printf("❌ Ошибка парсинга ответа токена: %v", err)
		return fmt.Errorf("ошибка парсинга ответа токена: %v", err)
	}

	// Сохраняем токен
	gc.accessToken = tokenResp.AccessToken
	gc.tokenExpires = tokenResp.ExpiresAt

	log.Printf("✅ Токен доступа получен, действителен до: %s",
		time.Unix(tokenResp.ExpiresAt, 0).Format("2006-01-02 15:04:05"))

	return nil
}

// uploadFile загружает файл в GigaChat API
func (gc *GigaChatClient) uploadFile(imageData []byte, filename string) (string, error) {
	log.Printf("📁 Загружаем файл в GigaChat: %s (%d байт)", filename, len(imageData))

	// Проверяем токен
	if err := gc.ensureValidToken(); err != nil {
		log.Printf("❌ Ошибка получения токена для загрузки файла: %v", err)
		return "", fmt.Errorf("ошибка получения токена: %v", err)
	}

	// Создаем multipart form data
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	// Добавляем поле purpose
	if err := writer.WriteField("purpose", "general"); err != nil {
		return "", fmt.Errorf("ошибка добавления purpose: %v", err)
	}

	// Создаем form field для файла с правильным MIME-типом
	h := make(map[string][]string)
	h["Content-Disposition"] = []string{fmt.Sprintf(`form-data; name="file"; filename="%s"`, filename)}
	h["Content-Type"] = []string{"image/png"} // Явно указываем MIME-тип PNG

	part, err := writer.CreatePart(h)
	if err != nil {
		return "", fmt.Errorf("ошибка создания form field: %v", err)
	}

	// Записываем данные изображения
	if _, err := part.Write(imageData); err != nil {
		return "", fmt.Errorf("ошибка записи данных изображения: %v", err)
	}

	// Закрываем writer
	if err := writer.Close(); err != nil {
		return "", fmt.Errorf("ошибка закрытия writer: %v", err)
	}

	// Создаем HTTP запрос
	req, err := http.NewRequest("POST", GIGACHAT_FILES_URL, &buf)
	if err != nil {
		return "", fmt.Errorf("ошибка создания запроса: %v", err)
	}

	// Устанавливаем заголовки
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+gc.accessToken)

	log.Printf("🌐 Отправляем файл на %s с MIME-типом image/png", GIGACHAT_FILES_URL)

	// Выполняем запрос
	resp, err := gc.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("ошибка выполнения запроса: %v", err)
	}
	defer resp.Body.Close()

	// Читаем ответ
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("ошибка чтения ответа: %v", err)
	}

	log.Printf("📥 Статус загрузки файла: %d", resp.StatusCode)

	if resp.StatusCode != http.StatusOK {
		log.Printf("❌ Ошибка загрузки файла: %s", string(body))
		return "", fmt.Errorf("ошибка загрузки файла: %d - %s", resp.StatusCode, string(body))
	}

	// Парсим ответ
	var uploadResp FileUploadResponse
	if err := json.Unmarshal(body, &uploadResp); err != nil {
		return "", fmt.Errorf("ошибка парсинга ответа загрузки: %v", err)
	}

	log.Printf("✅ Файл загружен с ID: %s", uploadResp.ID)
	return uploadResp.ID, nil
}

// ensureValidToken проверяет действительность токена и обновляет его при необходимости
func (gc *GigaChatClient) ensureValidToken() error {
	// НЕ используем мьютекс здесь, так как getAccessToken уже использует его
	log.Println("🔍 Проверяем действительность токена...")

	// Проверяем, есть ли токен и не истек ли он (с запасом в 5 минут)
	if gc.accessToken == "" || time.Now().Unix() > (gc.tokenExpires-300) {
		log.Println("🔄 Токен отсутствует или истекает, обновляем...")
		return gc.getAccessToken()
	}

	log.Println("✅ Токен действителен")
	return nil
}

// analyzeImage отправляет скриншот в GigaChat для анализа изображения
func (gc *GigaChatClient) analyzeImage(img image.Image) (string, error) {
	log.Println("🤖 Отправляем изображение в GigaChat для анализа...")

	// Проверяем токен
	if err := gc.ensureValidToken(); err != nil {
		log.Printf("❌ Ошибка получения токена для анализа: %v", err)
		return "", fmt.Errorf("ошибка получения токена: %v", err)
	}

	// Конвертируем изображение в PNG байты
	var imgBuffer bytes.Buffer
	if err := png.Encode(&imgBuffer, img); err != nil {
		log.Printf("❌ Ошибка кодирования изображения в PNG: %v", err)
		return "", fmt.Errorf("ошибка кодирования изображения: %v", err)
	}

	// Создаем имя файла с временной меткой
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	filename := fmt.Sprintf("screenshot_%s.png", timestamp)

	// Загружаем файл в GigaChat
	fileID, err := gc.uploadFile(imgBuffer.Bytes(), filename)
	if err != nil {
		log.Printf("❌ Ошибка загрузки файла: %v", err)
		return "", fmt.Errorf("ошибка загрузки файла: %v", err)
	}

	// Получаем размеры изображения для контекста
	bounds := img.Bounds()
	width := bounds.Dx()
	height := bounds.Dy()

	// Создаем сообщение с прикрепленным изображением
	prompt := fmt.Sprintf("Проанализируй это изображение размером %dx%d пикселей. "+
		"Опиши что ты видишь на изображении максимально подробно. "+
		"Определи тип контента (интерфейс приложения, веб-страница, документ, и т.д.) "+
		"и предложи возможные действия или анализ.", width, height)

	chatRequest := ChatRequest{
		Model: "GigaChat-Pro",
		Messages: []ChatMessage{
			{
				Role:    "user",
				Content: prompt,
				Attachments: []string{
					fileID,
				},
			},
		},
		Stream: false,
	}

	jsonData, err := json.Marshal(chatRequest)
	if err != nil {
		log.Printf("❌ Ошибка сериализации запроса чата: %v", err)
		return "", fmt.Errorf("ошибка сериализации запроса чата: %v", err)
	}

	// Логируем JSON для отладки (без полного содержимого, чтобы не засорять лог)
	log.Printf("📋 Отправляем запрос на анализ изображения с файлом ID: %s", fileID)

	// Создаем HTTP запрос
	req, err := http.NewRequest("POST", GIGACHAT_BASE_URL+"/chat/completions", bytes.NewBuffer(jsonData))
	if err != nil {
		log.Printf("❌ Ошибка создания запроса чата: %v", err)
		return "", fmt.Errorf("ошибка создания запроса чата: %v", err)
	}

	// Устанавливаем заголовки
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+gc.accessToken)

	log.Println("🚀 Отправляем запрос на анализ изображения...")

	// Выполняем запрос
	resp, err := gc.httpClient.Do(req)
	if err != nil {
		log.Printf("❌ Ошибка выполнения запроса анализа: %v", err)
		return "", fmt.Errorf("ошибка выполнения запроса чата: %v", err)
	}
	defer resp.Body.Close()

	// Читаем ответ
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("❌ Ошибка чтения ответа анализа: %v", err)
		return "", fmt.Errorf("ошибка чтения ответа чата: %v", err)
	}

	log.Printf("📥 Статус анализа: %d", resp.StatusCode)
	if resp.StatusCode != http.StatusOK {
		log.Printf("❌ Ошибка анализа: статус %d", resp.StatusCode)
		log.Printf("📥 Ответ сервера: %s", string(body))
		return "", fmt.Errorf("ошибка анализа: %d - %s", resp.StatusCode, string(body))
	}

	// Парсим ответ
	var chatResp ChatResponse
	if err := json.Unmarshal(body, &chatResp); err != nil {
		log.Printf("❌ Ошибка парсинга ответа анализа: %v", err)
		return "", fmt.Errorf("ошибка парсинга ответа чата: %v", err)
	}

	// Извлекаем ответ
	if len(chatResp.Choices) == 0 {
		log.Printf("❌ Пустой ответ от GigaChat")
		return "", fmt.Errorf("пустой ответ от GigaChat")
	}

	analysis := chatResp.Choices[0].Message.Content
	log.Printf("🎯 Анализ изображения от GigaChat получен: %d символов", len(analysis))

	return analysis, nil
}

func main() {
	log.Println("🚀 Запуск прозрачного окна с захватом экрана + GigaChat API")
	log.Println("📋 Основано на принципах из проекта free-cluely")
	log.Println("🖱️ Управление:")
	log.Println("   ✋ Зажмите левую кнопку мыши и перетащите окно")
	log.Println("   📸 Правый клик для захвата области экрана и анализа изображения в GigaChat")
	log.Println("   🔄 Средний клик (колесико) для переключения click-through режима")
	log.Println("   ⌨️  Ctrl+Alt+F12 для возврата к управлению окном (в click-through режиме)")
	log.Println("   💾 Скриншоты сохраняются в папку ./screenshots/")
	log.Println("   📄 Анализы GigaChat сохраняются в папку ./analysis/")
	log.Println("   ❌ Закройте окно для выхода")
	log.Println("")
	log.Println("🤖 GigaChat API интеграция активна! (полный анализ изображений)")
	log.Println("")

	transparentWindow := NewTransparentWindow()
	transparentWindow.Show()
	transparentWindow.RunApp()
}
