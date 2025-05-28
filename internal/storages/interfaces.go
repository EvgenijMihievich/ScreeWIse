package storages

import (
	"testtask/internal/models"
)

// ScreenshotRepository интерфейс для работы с скриншотами
type ScreenshotRepository interface {
	Save(screenshot *models.Screenshot) error
	GetByID(id string) (*models.Screenshot, error)
	GetAll() ([]*models.Screenshot, error)
	Delete(id string) error
}

// AnalysisRepository интерфейс для работы с анализами
type AnalysisRepository interface {
	Save(analysis *models.Analysis) error
	GetByID(id string) (*models.Analysis, error)
	GetByScreenshotID(screenshotID string) ([]*models.Analysis, error)
	GetAll() ([]*models.Analysis, error)
	Delete(id string) error
}

// WindowStateRepository интерфейс для работы с состоянием окна
type WindowStateRepository interface {
	Save(state *models.WindowState) error
	Load() (*models.WindowState, error)
	Clear() error
}

// ConfigRepository интерфейс для работы с конфигурацией
type ConfigRepository interface {
	LoadConfig() (*models.WindowConfig, error)
	SaveConfig(config *models.WindowConfig) error
}
