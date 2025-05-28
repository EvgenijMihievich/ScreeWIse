package service

import (
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"testtask/config"
	"testtask/internal/models"
)

// getEnv получает переменную окружения с значением по умолчанию
func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

// ScreenshotService сервис для работы со скриншотами
type ScreenshotService struct {
	config *config.Config
}

// NewScreenshotService создает новый сервис скриншотов
func NewScreenshotService(cfg *config.Config) *ScreenshotService {
	return &ScreenshotService{
		config: cfg,
	}
}

// CaptureArea захватывает область экрана
func (s *ScreenshotService) CaptureArea(x, y, width, height int32) (*models.Screenshot, error) {
	log.Printf("📱 Захватываем область: x=%d, y=%d, width=%d, height=%d", x, y, width, height)

	// Захватываем именно указанную область через PowerShell
	img, err := s.captureSpecificArea(x, y, width, height)
	if err != nil {
		return nil, fmt.Errorf("не удалось захватить область: %v", err)
	}

	// Создаем объект скриншота
	timestamp := time.Now().Format("2006-01-02_15-04-05")
	prefix := getEnv("TEMP_FILE_PREFIX", "screenshot_")
	filename := fmt.Sprintf("%s%s.png", prefix, timestamp)

	screenshot := models.NewScreenshot(img, filename)

	log.Printf("✅ Область экрана успешно захвачена: %dx%d", width, height)
	return screenshot, nil
}

// SaveScreenshot сохраняет скриншот в файл
func (s *ScreenshotService) SaveScreenshot(screenshot *models.Screenshot) error {
	if screenshot.Image == nil {
		return fmt.Errorf("нет изображения для сохранения")
	}

	// Создаем папку для скриншотов, если её нет
	screenshotDir := s.config.Files.ScreenshotDir
	if err := os.MkdirAll(screenshotDir, 0755); err != nil {
		return fmt.Errorf("не удалось создать папку для скриншотов: %v", err)
	}

	filepath := filepath.Join(screenshotDir, screenshot.Filename)

	// Создаем файл
	file, err := os.Create(filepath)
	if err != nil {
		return fmt.Errorf("не удалось создать файл: %v", err)
	}
	defer file.Close()

	// Сохраняем изображение в формате PNG
	if err := png.Encode(file, screenshot.Image); err != nil {
		return fmt.Errorf("не удалось сохранить изображение: %v", err)
	}

	screenshot.FilePath = filepath
	log.Printf("💾 Изображение сохранено: %s", filepath)
	return nil
}

// captureFullScreen захватывает весь экран через PowerShell
func (s *ScreenshotService) captureFullScreen() (image.Image, error) {
	log.Printf("🔧 Захватываем весь экран через PowerShell")

	// Создаем временный файл в системной временной папке
	tempFile := filepath.Join(os.TempDir(), fmt.Sprintf("temp_fullscreen_%d.png", time.Now().UnixNano()))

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
		return nil, fmt.Errorf("временный файл скриншота не был создан: %s", tempFile)
	}

	// Читаем изображение из временного файла
	file, err := os.Open(tempFile)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть временный файл скриншота: %v", err)
	}
	defer file.Close()
	defer os.Remove(tempFile) // Удаляем временный файл сразу после чтения

	img, err := png.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("не удалось декодировать PNG: %v", err)
	}

	log.Printf("✅ Полный экран захвачен через PowerShell: %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	return img, nil
}

// cropImage обрезает изображение до указанной области
func (s *ScreenshotService) cropImage(src image.Image, x, y, width, height int) image.Image {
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

// ConvertImageToBytes конвертирует изображение в байты PNG
func (s *ScreenshotService) ConvertImageToBytes(img image.Image) ([]byte, error) {
	if img == nil {
		return nil, fmt.Errorf("изображение не может быть nil")
	}

	// Создаем буфер для PNG данных
	var buf []byte
	w := &bytesWriter{buf: &buf}

	// Кодируем изображение в PNG
	if err := png.Encode(w, img); err != nil {
		return nil, fmt.Errorf("ошибка кодирования изображения в PNG: %v", err)
	}

	return buf, nil
}

// bytesWriter реализует io.Writer для записи в []byte
type bytesWriter struct {
	buf *[]byte
}

func (w *bytesWriter) Write(p []byte) (n int, err error) {
	*w.buf = append(*w.buf, p...)
	return len(p), nil
}

// captureSpecificArea захватывает конкретную область экрана через PowerShell
func (s *ScreenshotService) captureSpecificArea(x, y, width, height int32) (image.Image, error) {
	log.Printf("🔧 Захватываем область экрана: x=%d, y=%d, w=%d, h=%d", x, y, width, height)

	// Создаем временный файл в системной временной папке
	tempFile := filepath.Join(os.TempDir(), fmt.Sprintf("temp_capture_%d.png", time.Now().UnixNano()))

	// PowerShell команда для захвата конкретной области экрана
	psScript := fmt.Sprintf(`
Add-Type -AssemblyName System.Windows.Forms
Add-Type -AssemblyName System.Drawing
$bitmap = New-Object System.Drawing.Bitmap %d, %d
$graphics = [System.Drawing.Graphics]::FromImage($bitmap)
$graphics.CopyFromScreen(%d, %d, 0, 0, [System.Drawing.Size]::new(%d, %d))
$bitmap.Save('%s', [System.Drawing.Imaging.ImageFormat]::Png)
$graphics.Dispose()
$bitmap.Dispose()
`, width, height, x, y, width, height, tempFile)

	// Выполняем PowerShell команду
	cmd := exec.Command("powershell", "-Command", psScript)
	output, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("не удалось выполнить PowerShell команду: %v, output: %s", err, string(output))
	}

	// Проверяем что файл создался
	if _, err := os.Stat(tempFile); os.IsNotExist(err) {
		return nil, fmt.Errorf("временный файл скриншота не был создан: %s", tempFile)
	}

	// Читаем изображение из временного файла
	file, err := os.Open(tempFile)
	if err != nil {
		return nil, fmt.Errorf("не удалось открыть временный файл скриншота: %v", err)
	}
	defer file.Close()
	defer os.Remove(tempFile) // Удаляем временный файл сразу после чтения

	img, err := png.Decode(file)
	if err != nil {
		return nil, fmt.Errorf("не удалось декодировать PNG: %v", err)
	}

	log.Printf("✅ Область экрана захвачена: %dx%d", width, height)
	return img, nil
}
