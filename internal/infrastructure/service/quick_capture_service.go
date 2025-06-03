package service

import (
	"fmt"
	"image"
	"log"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"testtask/config"
	"testtask/internal/models"
)

// QuickCaptureService сервис для быстрого захвата скриншотов
type QuickCaptureService struct {
	config            *config.Config
	screenshotService *ScreenshotService
}

// Windows API для работы с экраном
var (
	gdi32                  = syscall.NewLazyDLL("gdi32.dll")
	createCompatibleDC     = gdi32.NewProc("CreateCompatibleDC")
	createCompatibleBitmap = gdi32.NewProc("CreateCompatibleBitmap")
	selectObject           = gdi32.NewProc("SelectObject")
	bitBlt                 = gdi32.NewProc("BitBlt")
	deleteDC               = gdi32.NewProc("DeleteDC")
	deleteObject           = gdi32.NewProc("DeleteObject")
	getDC                  = user32.NewProc("GetDC")
	releaseDC              = user32.NewProc("ReleaseDC")
	getSystemMetrics       = user32.NewProc("GetSystemMetrics")
	getDIBits              = gdi32.NewProc("GetDIBits")
)

// Windows constants
const (
	SRCCOPY        = 0x00CC0020
	SM_CXSCREEN    = 0
	SM_CYSCREEN    = 1
	DIB_RGB_COLORS = 0
	BI_RGB         = 0
)

// BITMAPINFOHEADER структура для работы с bitmap
type BITMAPINFOHEADER struct {
	Size          uint32
	Width         int32
	Height        int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// BITMAPINFO структура
type BITMAPINFO struct {
	Header BITMAPINFOHEADER
	Colors [1]uint32
}

// NewQuickCaptureService создает новый сервис быстрого захвата
func NewQuickCaptureService(cfg *config.Config) *QuickCaptureService {
	return &QuickCaptureService{
		config:            cfg,
		screenshotService: NewScreenshotService(cfg),
	}
}

// CaptureFullScreenFast быстро захватывает весь экран используя Windows GDI API
func (s *QuickCaptureService) CaptureFullScreenFast() (image.Image, error) {
	if runtime.GOOS != "windows" {
		// Fallback к обычному методу для других ОС
		return s.screenshotService.captureFullScreen()
	}

	start := time.Now()
	log.Printf("⚡ Быстрый захват экрана через GDI API...")

	// Получаем размеры экрана
	screenWidth, _, _ := getSystemMetrics.Call(SM_CXSCREEN)
	screenHeight, _, _ := getSystemMetrics.Call(SM_CYSCREEN)

	if screenWidth == 0 || screenHeight == 0 {
		return nil, fmt.Errorf("не удалось получить размеры экрана")
	}

	// Захватываем экран
	img, err := s.captureScreenGDI(int(screenWidth), int(screenHeight))
	if err != nil {
		return nil, fmt.Errorf("ошибка захвата экрана через GDI: %v", err)
	}

	elapsed := time.Since(start)
	log.Printf("✅ Быстрый захват экрана завершен за %v (%dx%d)", elapsed, screenWidth, screenHeight)

	return img, nil
}

// CaptureAreaFast быстро захватывает область экрана
func (s *QuickCaptureService) CaptureAreaFast(x, y, width, height int32) (*models.Screenshot, error) {
	start := time.Now()
	log.Printf("⚡ Быстрый захват области: x=%d, y=%d, w=%d, h=%d", x, y, width, height)

	var img image.Image
	var err error

	if runtime.GOOS == "windows" {
		// Используем прямой захват области через GDI
		img, err = s.captureAreaGDI(int(x), int(y), int(width), int(height))
	} else {
		// Fallback для других ОС
		fullImg, fullErr := s.screenshotService.captureFullScreen()
		if fullErr != nil {
			return nil, fullErr
		}
		img = s.screenshotService.cropImage(fullImg, int(x), int(y), int(width), int(height))
	}

	if err != nil {
		return nil, fmt.Errorf("ошибка быстрого захвата области: %v", err)
	}

	// Создаем объект скриншота
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	filename := fmt.Sprintf("quick_screenshot_%s.png", timestamp)
	screenshot := models.NewScreenshot(img, filename)

	// Сохраняем скриншот
	if err := s.screenshotService.SaveScreenshot(screenshot); err != nil {
		return nil, fmt.Errorf("не удалось сохранить скриншот: %v", err)
	}

	elapsed := time.Since(start)
	log.Printf("✅ Быстрый захват области завершен за %v", elapsed)

	return screenshot, nil
}

// captureScreenGDI захватывает весь экран используя Windows GDI API
func (s *QuickCaptureService) captureScreenGDI(width, height int) (image.Image, error) {
	// Получаем DC экрана
	screenDC, _, _ := getDC.Call(0)
	if screenDC == 0 {
		return nil, fmt.Errorf("не удалось получить DC экрана")
	}
	defer releaseDC.Call(0, screenDC)

	// Создаем совместимый DC
	memDC, _, _ := createCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, fmt.Errorf("не удалось создать совместимый DC")
	}
	defer deleteDC.Call(memDC)

	// Создаем совместимый bitmap
	bitmap, _, _ := createCompatibleBitmap.Call(screenDC, uintptr(width), uintptr(height))
	if bitmap == 0 {
		return nil, fmt.Errorf("не удалось создать bitmap")
	}
	defer deleteObject.Call(bitmap)

	// Выбираем bitmap в DC
	selectObject.Call(memDC, bitmap)

	// Копируем экран в bitmap
	ret, _, _ := bitBlt.Call(
		memDC,           // hdcDest
		0,               // xDest
		0,               // yDest
		uintptr(width),  // wDest
		uintptr(height), // hDest
		screenDC,        // hdcSrc
		0,               // xSrc
		0,               // ySrc
		SRCCOPY,         // rop
	)

	if ret == 0 {
		return nil, fmt.Errorf("не удалось скопировать экран в bitmap")
	}

	// Конвертируем bitmap в изображение Go
	return s.bitmapToImage(bitmap, width, height)
}

// captureAreaGDI захватывает конкретную область экрана используя Windows GDI API
func (s *QuickCaptureService) captureAreaGDI(x, y, width, height int) (image.Image, error) {
	// Получаем DC экрана
	screenDC, _, _ := getDC.Call(0)
	if screenDC == 0 {
		return nil, fmt.Errorf("не удалось получить DC экрана")
	}
	defer releaseDC.Call(0, screenDC)

	// Создаем совместимый DC
	memDC, _, _ := createCompatibleDC.Call(screenDC)
	if memDC == 0 {
		return nil, fmt.Errorf("не удалось создать совместимый DC")
	}
	defer deleteDC.Call(memDC)

	// Создаем совместимый bitmap
	bitmap, _, _ := createCompatibleBitmap.Call(screenDC, uintptr(width), uintptr(height))
	if bitmap == 0 {
		return nil, fmt.Errorf("не удалось создать bitmap")
	}
	defer deleteObject.Call(bitmap)

	// Выбираем bitmap в DC
	selectObject.Call(memDC, bitmap)

	// Копируем область экрана в bitmap
	ret, _, _ := bitBlt.Call(
		memDC,           // hdcDest
		0,               // xDest
		0,               // yDest
		uintptr(width),  // wDest
		uintptr(height), // hDest
		screenDC,        // hdcSrc
		uintptr(x),      // xSrc
		uintptr(y),      // ySrc
		SRCCOPY,         // rop
	)

	if ret == 0 {
		return nil, fmt.Errorf("не удалось скопировать область экрана в bitmap")
	}

	// Конвертируем bitmap в изображение Go
	return s.bitmapToImage(bitmap, width, height)
}

// bitmapToImage конвертирует Windows bitmap в image.Image
func (s *QuickCaptureService) bitmapToImage(bitmap uintptr, width, height int) (image.Image, error) {
	// Получаем DC экрана для получения данных bitmap
	screenDC, _, _ := getDC.Call(0)
	if screenDC == 0 {
		return nil, fmt.Errorf("не удалось получить DC экрана")
	}
	defer releaseDC.Call(0, screenDC)

	// Подготавливаем структуру BITMAPINFO
	bi := BITMAPINFO{
		Header: BITMAPINFOHEADER{
			Size:        uint32(unsafe.Sizeof(BITMAPINFOHEADER{})),
			Width:       int32(width),
			Height:      -int32(height), // Отрицательная высота для top-down bitmap
			Planes:      1,
			BitCount:    32, // 32 бит на пиксель (BGRA)
			Compression: BI_RGB,
		},
	}

	// Вычисляем размер буфера
	stride := ((width*32 + 31) / 32) * 4 // Выравнивание по 4 байта
	bufferSize := stride * height
	buffer := make([]byte, bufferSize)

	// Получаем данные bitmap
	ret, _, _ := getDIBits.Call(
		screenDC,                            // hdc
		bitmap,                              // hbm
		0,                                   // start scan line
		uintptr(height),                     // number of scan lines
		uintptr(unsafe.Pointer(&buffer[0])), // buffer
		uintptr(unsafe.Pointer(&bi)),        // bitmap info
		DIB_RGB_COLORS,                      // usage
	)

	if ret == 0 {
		return nil, fmt.Errorf("не удалось получить данные bitmap")
	}

	// Создаем изображение Go
	img := image.NewRGBA(image.Rect(0, 0, width, height))

	// Конвертируем BGRA в RGBA
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			srcIndex := y*stride + x*4
			if srcIndex+3 < len(buffer) {
				b := buffer[srcIndex]
				g := buffer[srcIndex+1]
				r := buffer[srcIndex+2]
				a := buffer[srcIndex+3]

				dstIndex := (y*width + x) * 4
				img.Pix[dstIndex] = r   // R
				img.Pix[dstIndex+1] = g // G
				img.Pix[dstIndex+2] = b // B
				img.Pix[dstIndex+3] = a // A
			}
		}
	}

	return img, nil
}

// CaptureScreenInstant мгновенный захват всего экрана с минимальными задержками
func (s *QuickCaptureService) CaptureScreenInstant() (*models.Screenshot, error) {
	start := time.Now()
	log.Printf("⚡ Мгновенный захват экрана...")

	// Быстрый захват
	img, err := s.CaptureFullScreenFast()
	if err != nil {
		return nil, fmt.Errorf("ошибка мгновенного захвата: %v", err)
	}

	// Создаем объект скриншота
	timestamp := time.Now().Format("2006-01-02_15-04-05-000")
	filename := fmt.Sprintf("instant_screenshot_%s.png", timestamp)
	screenshot := models.NewScreenshot(img, filename)

	// Сохраняем скриншот асинхронно для максимальной скорости
	go func() {
		if err := s.screenshotService.SaveScreenshot(screenshot); err != nil {
			log.Printf("❌ Ошибка асинхронного сохранения скриншота: %v", err)
		}
	}()

	elapsed := time.Since(start)
	log.Printf("✅ Мгновенный захват завершен за %v", elapsed)

	return screenshot, nil
}
