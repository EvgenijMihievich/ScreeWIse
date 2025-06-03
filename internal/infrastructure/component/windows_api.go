//go:build windows

package component

import (
	"fmt"
	"log"
	"syscall"
	"unsafe"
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

	// Клавиши стрелок
	VK_LEFT  = 0x25 // Стрелка влево
	VK_UP    = 0x26 // Стрелка вверх
	VK_RIGHT = 0x27 // Стрелка вправо
	VK_DOWN  = 0x28 // Стрелка вниз
)

// WindowsAPI обертка для Windows API функций
type WindowsAPI struct {
	// User32 DLL
	user32                         *syscall.LazyDLL
	procSetWindowLongPtr           *syscall.LazyProc
	procGetWindowLongPtr           *syscall.LazyProc
	procSetLayeredWindowAttributes *syscall.LazyProc
	procSetWindowPos               *syscall.LazyProc
	procFindWindow                 *syscall.LazyProc
	procGetWindowRect              *syscall.LazyProc
	procGetDC                      *syscall.LazyProc
	procReleaseDC                  *syscall.LazyProc
	procRegisterHotKey             *syscall.LazyProc
	procUnregisterHotKey           *syscall.LazyProc
	procGetMessage                 *syscall.LazyProc
	procTranslateMessage           *syscall.LazyProc
	procDispatchMessage            *syscall.LazyProc
	procGetAsyncKeyState           *syscall.LazyProc

	// GDI32 DLL
	gdi32                      *syscall.LazyDLL
	procCreateCompatibleDC     *syscall.LazyProc
	procCreateCompatibleBitmap *syscall.LazyProc
	procSelectObject           *syscall.LazyProc
	procBitBlt                 *syscall.LazyProc
	procDeleteObject           *syscall.LazyProc
	procDeleteDC               *syscall.LazyProc
	procGetDIBits              *syscall.LazyProc
	procGetClientRect          *syscall.LazyProc
	procClientToScreen         *syscall.LazyProc
}

// NewWindowsAPI создает новый экземпляр Windows API
func NewWindowsAPI() *WindowsAPI {
	api := &WindowsAPI{
		user32: syscall.NewLazyDLL("user32.dll"),
		gdi32:  syscall.NewLazyDLL("gdi32.dll"),
	}

	// Инициализируем процедуры User32
	api.procSetWindowLongPtr = api.user32.NewProc("SetWindowLongPtrW")
	api.procGetWindowLongPtr = api.user32.NewProc("GetWindowLongPtrW")
	api.procSetLayeredWindowAttributes = api.user32.NewProc("SetLayeredWindowAttributes")
	api.procSetWindowPos = api.user32.NewProc("SetWindowPos")
	api.procFindWindow = api.user32.NewProc("FindWindowW")
	api.procGetWindowRect = api.user32.NewProc("GetWindowRect")
	api.procGetDC = api.user32.NewProc("GetDC")
	api.procReleaseDC = api.user32.NewProc("ReleaseDC")
	api.procRegisterHotKey = api.user32.NewProc("RegisterHotKey")
	api.procUnregisterHotKey = api.user32.NewProc("UnregisterHotKey")
	api.procGetMessage = api.user32.NewProc("GetMessageW")
	api.procTranslateMessage = api.user32.NewProc("TranslateMessage")
	api.procDispatchMessage = api.user32.NewProc("DispatchMessageW")
	api.procGetAsyncKeyState = api.user32.NewProc("GetAsyncKeyState")

	// Инициализируем процедуры GDI32
	api.procCreateCompatibleDC = api.gdi32.NewProc("CreateCompatibleDC")
	api.procCreateCompatibleBitmap = api.gdi32.NewProc("CreateCompatibleBitmap")
	api.procSelectObject = api.gdi32.NewProc("SelectObject")
	api.procBitBlt = api.gdi32.NewProc("BitBlt")
	api.procDeleteObject = api.gdi32.NewProc("DeleteObject")
	api.procDeleteDC = api.gdi32.NewProc("DeleteDC")
	api.procGetDIBits = api.gdi32.NewProc("GetDIBits")
	api.procGetClientRect = api.user32.NewProc("GetClientRect")
	api.procClientToScreen = api.user32.NewProc("ClientToScreen")

	return api
}

// FindWindow находит окно по заголовку
func (api *WindowsAPI) FindWindow(title string) (uintptr, error) {
	titlePtr, err := syscall.UTF16PtrFromString(title)
	if err != nil {
		return 0, fmt.Errorf("ошибка преобразования заголовка: %v", err)
	}

	hwnd, _, _ := api.procFindWindow.Call(0, uintptr(unsafe.Pointer(titlePtr)))
	if hwnd == 0 {
		return 0, fmt.Errorf("окно с заголовком '%s' не найдено", title)
	}

	return hwnd, nil
}

// FindWindowByPartialTitle находит окно по частичному совпадению заголовка
func (api *WindowsAPI) FindWindowByPartialTitle(partialTitle string) (uintptr, error) {
	// Попробуем найти окно с точным заголовком
	if hwnd, err := api.FindWindow(partialTitle); err == nil {
		return hwnd, nil
	}

	// Если не нашли, попробуем поиск по Fyne заголовку
	fyneTitle := "Transparent Overlay - Fyne Application"
	if hwnd, err := api.FindWindow(fyneTitle); err == nil {
		return hwnd, nil
	}

	// Попробуем более общий поиск
	possibleTitles := []string{
		partialTitle,
		partialTitle + " - Fyne Application",
		"Fyne Application",
	}

	for _, title := range possibleTitles {
		if hwnd, err := api.FindWindow(title); err == nil {
			log.Printf("🔍 Окно найдено по заголовку: '%s'", title)
			return hwnd, nil
		}
	}

	return 0, fmt.Errorf("окно с заголовком содержащим '%s' не найдено", partialTitle)
}

// GetWindowRect получает размеры окна
func (api *WindowsAPI) GetWindowRect(hwnd uintptr) (x, y, width, height int32, err error) {
	var rect [4]int32
	ret, _, _ := api.procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rect[0])))
	if ret == 0 {
		return 0, 0, 0, 0, fmt.Errorf("не удалось получить размеры окна")
	}

	return rect[0], rect[1], rect[2] - rect[0], rect[3] - rect[1], nil
}

// GetClientRect получает размеры клиентской области окна
func (api *WindowsAPI) GetClientRect(hwnd uintptr) (width, height int32, err error) {
	var rect [4]int32
	ret, _, _ := api.procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&rect[0])))
	if ret == 0 {
		return 0, 0, fmt.Errorf("не удалось получить размеры клиентской области")
	}

	return rect[2] - rect[0], rect[3] - rect[1], nil
}

// ClientToScreen преобразует координаты клиентской области в экранные координаты
func (api *WindowsAPI) ClientToScreen(hwnd uintptr, x, y int32) (screenX, screenY int32, err error) {
	point := [2]int32{x, y}
	ret, _, _ := api.procClientToScreen.Call(hwnd, uintptr(unsafe.Pointer(&point[0])))
	if ret == 0 {
		return 0, 0, fmt.Errorf("не удалось преобразовать координаты")
	}

	return point[0], point[1], nil
}

// GetClientAreaScreenCoords получает координаты клиентской области в экранных координатах
func (api *WindowsAPI) GetClientAreaScreenCoords(hwnd uintptr) (x, y, width, height int32, err error) {
	// Получаем размеры клиентской области
	clientWidth, clientHeight, err := api.GetClientRect(hwnd)
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("ошибка получения клиентской области: %v", err)
	}

	// Преобразуем левый верхний угол клиентской области в экранные координаты
	screenX, screenY, err := api.ClientToScreen(hwnd, 0, 0)
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("ошибка преобразования координат: %v", err)
	}

	return screenX, screenY, clientWidth, clientHeight, nil
}

// SetWindowTransparency устанавливает прозрачность окна
func (api *WindowsAPI) SetWindowTransparency(hwnd uintptr, transparency uint8, clickThrough bool) error {
	// Получаем текущий стиль
	exStyle, _, _ := api.procGetWindowLongPtr.Call(hwnd, GWL_EXSTYLE)

	// Устанавливаем новый стиль
	newStyle := exStyle | WS_EX_LAYERED | WS_EX_TOPMOST
	if clickThrough {
		newStyle |= WS_EX_TRANSPARENT
	} else {
		newStyle &^= WS_EX_TRANSPARENT
	}

	ret, _, _ := api.procSetWindowLongPtr.Call(hwnd, GWL_EXSTYLE, newStyle)
	if ret == 0 {
		return fmt.Errorf("не удалось установить стиль окна")
	}

	// Устанавливаем прозрачность
	ret, _, _ = api.procSetLayeredWindowAttributes.Call(
		hwnd,
		0,
		uintptr(transparency),
		LWA_ALPHA,
	)

	if ret == 0 {
		return fmt.Errorf("не удалось установить прозрачность")
	}

	log.Printf("✨ Прозрачность установлена: %d/255, click-through: %v", transparency, clickThrough)
	return nil
}

// SetWindowTopmost делает окно поверх всех
func (api *WindowsAPI) SetWindowTopmost(hwnd uintptr) error {
	ret, _, _ := api.procSetWindowPos.Call(
		hwnd,
		HWND_TOPMOST,
		0, 0, 0, 0,
		SWP_NOMOVE|SWP_NOSIZE|SWP_SHOWWINDOW,
	)

	if ret == 0 {
		return fmt.Errorf("не удалось установить окно поверх всех")
	}

	log.Println("🔝 Окно установлено поверх всех")
	return nil
}

// MoveWindow перемещает окно
func (api *WindowsAPI) MoveWindow(hwnd uintptr, x, y int32) error {
	ret, _, _ := api.procSetWindowPos.Call(
		hwnd,
		0,
		uintptr(x),
		uintptr(y),
		0, 0,
		SWP_NOSIZE|SWP_SHOWWINDOW,
	)

	if ret == 0 {
		return fmt.Errorf("не удалось переместить окно")
	}

	return nil
}

// CheckKeyPressed проверяет нажатие клавиши
func (api *WindowsAPI) CheckKeyPressed(vkey int) bool {
	state, _, _ := api.procGetAsyncKeyState.Call(uintptr(vkey))
	return state&0x8000 != 0
}

// CheckHotKeyPressed проверяет нажатие комбинации Ctrl+Alt+F12
func (api *WindowsAPI) CheckHotKeyPressed() bool {
	ctrlPressed := api.CheckKeyPressed(VK_CONTROL) ||
		api.CheckKeyPressed(VK_LCONTROL) ||
		api.CheckKeyPressed(VK_RCONTROL)

	altPressed := api.CheckKeyPressed(VK_MENU) ||
		api.CheckKeyPressed(VK_LMENU) ||
		api.CheckKeyPressed(VK_RMENU)

	f12Pressed := api.CheckKeyPressed(VK_F12)

	return ctrlPressed && altPressed && f12Pressed
}

// GetScreenDC получает контекст устройства экрана
func (api *WindowsAPI) GetScreenDC() uintptr {
	hdc, _, _ := api.procGetDC.Call(0)
	return hdc
}

// ReleaseDC освобождает контекст устройства
func (api *WindowsAPI) ReleaseDC(hwnd, hdc uintptr) {
	api.procReleaseDC.Call(hwnd, hdc)
}

// CreateCompatibleDC создает совместимый контекст устройства
func (api *WindowsAPI) CreateCompatibleDC(hdc uintptr) uintptr {
	hdcMem, _, _ := api.procCreateCompatibleDC.Call(hdc)
	return hdcMem
}

// CreateCompatibleBitmap создает совместимый битмап
func (api *WindowsAPI) CreateCompatibleBitmap(hdc uintptr, width, height int32) uintptr {
	hBitmap, _, _ := api.procCreateCompatibleBitmap.Call(hdc, uintptr(width), uintptr(height))
	return hBitmap
}

// SelectObject выбирает объект в контекст устройства
func (api *WindowsAPI) SelectObject(hdc, obj uintptr) uintptr {
	oldObj, _, _ := api.procSelectObject.Call(hdc, obj)
	return oldObj
}

// BitBlt копирует битовые данные
func (api *WindowsAPI) BitBlt(hdcDest uintptr, xDest, yDest, width, height int32, hdcSrc uintptr, xSrc, ySrc int32) bool {
	ret, _, _ := api.procBitBlt.Call(
		hdcDest,
		uintptr(xDest), uintptr(yDest),
		uintptr(width), uintptr(height),
		hdcSrc,
		uintptr(xSrc), uintptr(ySrc),
		SRCCOPY|CAPTUREBLT,
	)
	return ret != 0
}

// DeleteObject удаляет графический объект
func (api *WindowsAPI) DeleteObject(obj uintptr) {
	api.procDeleteObject.Call(obj)
}

// DeleteDC удаляет контекст устройства
func (api *WindowsAPI) DeleteDC(hdc uintptr) {
	api.procDeleteDC.Call(hdc)
}

// GetFyneContentAreaCoords получает точные координаты области содержимого Fyne окна
// с учетом заголовка, рамок и внутренних отступов Fyne
func (api *WindowsAPI) GetFyneContentAreaCoords(hwnd uintptr) (x, y, width, height int32, err error) {
	// Получаем координаты всего окна
	windowX, windowY, windowWidth, windowHeight, err := api.GetWindowRect(hwnd)
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("ошибка получения координат окна: %v", err)
	}

	// Получаем размеры клиентской области
	clientWidth, clientHeight, err := api.GetClientRect(hwnd)
	if err != nil {
		return 0, 0, 0, 0, fmt.Errorf("ошибка получения клиентской области: %v", err)
	}

	// Вычисляем размеры рамок окна
	borderWidth := (windowWidth - clientWidth) / 2
	titleBarHeight := windowHeight - clientHeight - borderWidth

	// Координаты клиентской области в экранных координатах
	clientX := windowX + borderWidth
	clientY := windowY + titleBarHeight

	// Для Fyne окон нужно учесть дополнительные отступы
	// Fyne обычно добавляет небольшие отступы внутри клиентской области
	fyneMarginX := int32(8) // Примерный отступ Fyne слева/справа
	fyneMarginY := int32(8) // Примерный отступ Fyne сверху/снизу

	// Итоговые координаты области содержимого
	contentX := clientX + fyneMarginX
	contentY := clientY + fyneMarginY
	contentWidth := clientWidth - (fyneMarginX * 2)
	contentHeight := clientHeight - (fyneMarginY * 2)

	// Проверяем что размеры положительные
	if contentWidth <= 0 || contentHeight <= 0 {
		// Fallback к клиентской области без отступов
		contentX = clientX
		contentY = clientY
		contentWidth = clientWidth
		contentHeight = clientHeight
	}

	log.Printf("🔍 Анализ окна:")
	log.Printf("   Окно: x=%d, y=%d, w=%d, h=%d", windowX, windowY, windowWidth, windowHeight)
	log.Printf("   Клиент: x=%d, y=%d, w=%d, h=%d", clientX, clientY, clientWidth, clientHeight)
	log.Printf("   Рамки: border=%d, title=%d", borderWidth, titleBarHeight)
	log.Printf("   Содержимое: x=%d, y=%d, w=%d, h=%d", contentX, contentY, contentWidth, contentHeight)

	return contentX, contentY, contentWidth, contentHeight, nil
}

// GetWindowContentBounds получает границы содержимого окна с автоматическим определением типа
func (api *WindowsAPI) GetWindowContentBounds(hwnd uintptr) (x, y, width, height int32, err error) {
	// Сначала пробуем получить точные координаты для Fyne
	fyneX, fyneY, fyneWidth, fyneHeight, fyneErr := api.GetFyneContentAreaCoords(hwnd)
	if fyneErr == nil && fyneWidth > 0 && fyneHeight > 0 {
		return fyneX, fyneY, fyneWidth, fyneHeight, nil
	}

	// Если не получилось, используем клиентскую область
	clientX, clientY, clientWidth, clientHeight, clientErr := api.GetClientAreaScreenCoords(hwnd)
	if clientErr == nil && clientWidth > 0 && clientHeight > 0 {
		return clientX, clientY, clientWidth, clientHeight, nil
	}

	// В крайнем случае используем координаты всего окна
	return api.GetWindowRect(hwnd)
}

// CheckCtrlArrowPressed проверяет нажатие комбинации Ctrl + стрелка
func (api *WindowsAPI) CheckCtrlArrowPressed() (int, bool) {
	// Проверяем нажатие Ctrl
	ctrlPressed := api.CheckKeyPressed(VK_CONTROL) ||
		api.CheckKeyPressed(VK_LCONTROL) ||
		api.CheckKeyPressed(VK_RCONTROL)

	if !ctrlPressed {
		return 0, false
	}

	// Проверяем какая стрелка нажата
	if api.CheckKeyPressed(VK_UP) {
		return 0, true // ArrowUp
	}
	if api.CheckKeyPressed(VK_DOWN) {
		return 1, true // ArrowDown
	}
	if api.CheckKeyPressed(VK_LEFT) {
		return 2, true // ArrowLeft
	}
	if api.CheckKeyPressed(VK_RIGHT) {
		return 3, true // ArrowRight
	}

	return 0, false
}
