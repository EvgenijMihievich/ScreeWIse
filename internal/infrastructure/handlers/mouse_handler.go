package handlers

import (
	"log"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/widget"

	"testtask/internal/models"
	"testtask/internal/modules/window"
)

// MouseHandler обрабатывает события мыши для перемещения
type MouseHandler struct {
	widget.BaseWidget
	windowService *window.Service
}

// NewMouseHandler создает новый обработчик мыши
func NewMouseHandler(service *window.Service) *MouseHandler {
	handler := &MouseHandler{
		windowService: service,
	}
	handler.ExtendBaseWidget(handler)
	return handler
}

// SetWindowService устанавливает сервис окна
func (m *MouseHandler) SetWindowService(service *window.Service) {
	m.windowService = service
}

// CreateRenderer создает рендерер для виджета
func (m *MouseHandler) CreateRenderer() fyne.WidgetRenderer {
	return &mouseRenderer{handler: m}
}

// mouseRenderer рендерер для обработчика мыши
type mouseRenderer struct {
	handler *MouseHandler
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

// MouseDown обрабатывает нажатие кнопки мыши
func (m *MouseHandler) MouseDown(event *desktop.MouseEvent) {
	if m.windowService == nil {
		log.Printf("⚠️ WindowService не инициализирован")
		return
	}

	mouseEvent := &models.MouseEvent{
		Type:   models.MouseDown,
		Button: m.convertMouseButton(event.Button),
		X:      event.Position.X,
		Y:      event.Position.Y,
	}

	if err := m.windowService.HandleMouseEvent(mouseEvent); err != nil {
		log.Printf("❌ Ошибка обработки события мыши (нажатие): %v", err)
	}
}

// MouseUp обрабатывает отпускание кнопки мыши
func (m *MouseHandler) MouseUp(event *desktop.MouseEvent) {
	if m.windowService == nil {
		log.Printf("⚠️ WindowService не инициализирован")
		return
	}

	mouseEvent := &models.MouseEvent{
		Type:   models.MouseUp,
		Button: m.convertMouseButton(event.Button),
		X:      event.Position.X,
		Y:      event.Position.Y,
	}

	if err := m.windowService.HandleMouseEvent(mouseEvent); err != nil {
		log.Printf("❌ Ошибка обработки события мыши (отпускание): %v", err)
	}
}

// MouseMoved обрабатывает движение мыши
func (m *MouseHandler) MouseMoved(event *desktop.MouseEvent) {
	if m.windowService == nil {
		return // Не логируем, так как движение мыши происходит часто
	}

	mouseEvent := &models.MouseEvent{
		Type: models.MouseMove,
		X:    event.Position.X,
		Y:    event.Position.Y,
	}

	if err := m.windowService.HandleMouseEvent(mouseEvent); err != nil {
		log.Printf("❌ Ошибка обработки события мыши (движение): %v", err)
	}
}

// convertMouseButton конвертирует кнопку мыши Fyne в модель
func (m *MouseHandler) convertMouseButton(button desktop.MouseButton) models.MouseButton {
	switch button {
	case desktop.MouseButtonPrimary:
		return models.MouseButtonPrimary
	case desktop.MouseButtonSecondary:
		return models.MouseButtonSecondary
	case desktop.MouseButtonTertiary:
		return models.MouseButtonTertiary
	default:
		return models.MouseButtonPrimary
	}
}
