package storages

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"testtask/internal/models"
)

// FileScreenshotRepository файловая реализация репозитория скриншотов
type FileScreenshotRepository struct {
	dataDir string
}

// NewFileScreenshotRepository создает новый файловый репозиторий скриншотов
func NewFileScreenshotRepository(dataDir string) *FileScreenshotRepository {
	return &FileScreenshotRepository{
		dataDir: dataDir,
	}
}

// Save сохраняет скриншот
func (r *FileScreenshotRepository) Save(screenshot *models.Screenshot) error {
	// Создаем директорию если её нет
	if err := os.MkdirAll(r.dataDir, 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию: %v", err)
	}

	// Сохраняем метаданные скриншота
	metaFile := filepath.Join(r.dataDir, screenshot.ID+".json")
	data, err := json.MarshalIndent(screenshot, "", "  ")
	if err != nil {
		return fmt.Errorf("ошибка сериализации: %v", err)
	}

	if err := os.WriteFile(metaFile, data, 0644); err != nil {
		return fmt.Errorf("ошибка записи файла: %v", err)
	}

	return nil
}

// GetByID получает скриншот по ID
func (r *FileScreenshotRepository) GetByID(id string) (*models.Screenshot, error) {
	metaFile := filepath.Join(r.dataDir, id+".json")

	data, err := os.ReadFile(metaFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("скриншот с ID %s не найден", id)
		}
		return nil, fmt.Errorf("ошибка чтения файла: %v", err)
	}

	var screenshot models.Screenshot
	if err := json.Unmarshal(data, &screenshot); err != nil {
		return nil, fmt.Errorf("ошибка десериализации: %v", err)
	}

	return &screenshot, nil
}

// GetAll получает все скриншоты
func (r *FileScreenshotRepository) GetAll() ([]*models.Screenshot, error) {
	if _, err := os.Stat(r.dataDir); os.IsNotExist(err) {
		return []*models.Screenshot{}, nil
	}

	files, err := filepath.Glob(filepath.Join(r.dataDir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("ошибка поиска файлов: %v", err)
	}

	var screenshots []*models.Screenshot
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue // Пропускаем файлы с ошибками
		}

		var screenshot models.Screenshot
		if err := json.Unmarshal(data, &screenshot); err != nil {
			continue // Пропускаем файлы с ошибками парсинга
		}

		screenshots = append(screenshots, &screenshot)
	}

	return screenshots, nil
}

// Delete удаляет скриншот
func (r *FileScreenshotRepository) Delete(id string) error {
	metaFile := filepath.Join(r.dataDir, id+".json")

	if err := os.Remove(metaFile); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("скриншот с ID %s не найден", id)
		}
		return fmt.Errorf("ошибка удаления файла: %v", err)
	}

	return nil
}

// FileAnalysisRepository файловая реализация репозитория анализов
type FileAnalysisRepository struct {
	dataDir string
}

// NewFileAnalysisRepository создает новый файловый репозиторий анализов
func NewFileAnalysisRepository(dataDir string) *FileAnalysisRepository {
	return &FileAnalysisRepository{
		dataDir: dataDir,
	}
}

// Save сохраняет анализ
func (r *FileAnalysisRepository) Save(analysis *models.Analysis) error {
	// Создаем директорию если её нет
	if err := os.MkdirAll(r.dataDir, 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию: %v", err)
	}

	// Сохраняем метаданные анализа
	metaFile := filepath.Join(r.dataDir, analysis.ID+".json")
	data, err := json.MarshalIndent(analysis, "", "  ")
	if err != nil {
		return fmt.Errorf("ошибка сериализации: %v", err)
	}

	if err := os.WriteFile(metaFile, data, 0644); err != nil {
		return fmt.Errorf("ошибка записи файла: %v", err)
	}

	return nil
}

// GetByID получает анализ по ID
func (r *FileAnalysisRepository) GetByID(id string) (*models.Analysis, error) {
	metaFile := filepath.Join(r.dataDir, id+".json")

	data, err := os.ReadFile(metaFile)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("анализ с ID %s не найден", id)
		}
		return nil, fmt.Errorf("ошибка чтения файла: %v", err)
	}

	var analysis models.Analysis
	if err := json.Unmarshal(data, &analysis); err != nil {
		return nil, fmt.Errorf("ошибка десериализации: %v", err)
	}

	return &analysis, nil
}

// GetByScreenshotID получает анализы по ID скриншота
func (r *FileAnalysisRepository) GetByScreenshotID(screenshotID string) ([]*models.Analysis, error) {
	all, err := r.GetAll()
	if err != nil {
		return nil, err
	}

	var result []*models.Analysis
	for _, analysis := range all {
		if analysis.ScreenshotID == screenshotID {
			result = append(result, analysis)
		}
	}

	return result, nil
}

// GetAll получает все анализы
func (r *FileAnalysisRepository) GetAll() ([]*models.Analysis, error) {
	if _, err := os.Stat(r.dataDir); os.IsNotExist(err) {
		return []*models.Analysis{}, nil
	}

	files, err := filepath.Glob(filepath.Join(r.dataDir, "*.json"))
	if err != nil {
		return nil, fmt.Errorf("ошибка поиска файлов: %v", err)
	}

	var analyses []*models.Analysis
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			continue // Пропускаем файлы с ошибками
		}

		var analysis models.Analysis
		if err := json.Unmarshal(data, &analysis); err != nil {
			continue // Пропускаем файлы с ошибками парсинга
		}

		analyses = append(analyses, &analysis)
	}

	return analyses, nil
}

// Delete удаляет анализ
func (r *FileAnalysisRepository) Delete(id string) error {
	metaFile := filepath.Join(r.dataDir, id+".json")

	if err := os.Remove(metaFile); err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("анализ с ID %s не найден", id)
		}
		return fmt.Errorf("ошибка удаления файла: %v", err)
	}

	return nil
}

// FileWindowStateRepository файловая реализация репозитория состояния окна
type FileWindowStateRepository struct {
	filePath string
}

// NewFileWindowStateRepository создает новый файловый репозиторий состояния окна
func NewFileWindowStateRepository(filePath string) *FileWindowStateRepository {
	return &FileWindowStateRepository{
		filePath: filePath,
	}
}

// Save сохраняет состояние окна
func (r *FileWindowStateRepository) Save(state *models.WindowState) error {
	// Создаем директорию если её нет
	dir := filepath.Dir(r.filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию: %v", err)
	}

	// Блокируем состояние для чтения
	state.Mutex.RLock()
	defer state.Mutex.RUnlock()

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return fmt.Errorf("ошибка сериализации: %v", err)
	}

	if err := os.WriteFile(r.filePath, data, 0644); err != nil {
		return fmt.Errorf("ошибка записи файла: %v", err)
	}

	return nil
}

// Load загружает состояние окна
func (r *FileWindowStateRepository) Load() (*models.WindowState, error) {
	if _, err := os.Stat(r.filePath); os.IsNotExist(err) {
		return models.NewWindowState(), nil // Возвращаем состояние по умолчанию
	}

	data, err := os.ReadFile(r.filePath)
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения файла: %v", err)
	}

	var state models.WindowState
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, fmt.Errorf("ошибка десериализации: %v", err)
	}

	return &state, nil
}

// Clear очищает состояние окна
func (r *FileWindowStateRepository) Clear() error {
	if err := os.Remove(r.filePath); err != nil {
		if os.IsNotExist(err) {
			return nil // Файл уже не существует
		}
		return fmt.Errorf("ошибка удаления файла: %v", err)
	}

	return nil
}

// FileConfigRepository файловая реализация репозитория конфигурации
type FileConfigRepository struct {
	filePath string
}

// NewFileConfigRepository создает новый файловый репозиторий конфигурации
func NewFileConfigRepository(filePath string) *FileConfigRepository {
	return &FileConfigRepository{
		filePath: filePath,
	}
}

// LoadConfig загружает конфигурацию
func (r *FileConfigRepository) LoadConfig() (*models.WindowConfig, error) {
	if _, err := os.Stat(r.filePath); os.IsNotExist(err) {
		return &models.WindowConfig{
			Width:        600,
			Height:       400,
			X:            100,
			Y:            100,
			Transparency: 30,
			Title:        "Transparent Overlay",
			Decorated:    false,
			Topmost:      true,
		}, nil // Возвращаем конфигурацию по умолчанию
	}

	data, err := os.ReadFile(r.filePath)
	if err != nil {
		return nil, fmt.Errorf("ошибка чтения файла: %v", err)
	}

	var config models.WindowConfig
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("ошибка десериализации: %v", err)
	}

	return &config, nil
}

// SaveConfig сохраняет конфигурацию
func (r *FileConfigRepository) SaveConfig(config *models.WindowConfig) error {
	// Создаем директорию если её нет
	dir := filepath.Dir(r.filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("не удалось создать директорию: %v", err)
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("ошибка сериализации: %v", err)
	}

	if err := os.WriteFile(r.filePath, data, 0644); err != nil {
		return fmt.Errorf("ошибка записи файла: %v", err)
	}

	return nil
}
