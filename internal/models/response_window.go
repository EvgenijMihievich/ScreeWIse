package models

import (
	"sync"
	"time"
)

// ResponseWindowState представляет состояние окна ответов ИИ
type ResponseWindowState struct {
	// Позиция и размеры
	X      int32 `json:"x"`
	Y      int32 `json:"y"`
	Width  int32 `json:"width"`
	Height int32 `json:"height"`

	// Состояние окна
	Visible            bool  `json:"visible"`
	HasActiveContent   bool  `json:"has_active_content"`
	IdleTransparency   uint8 `json:"idle_transparency"`
	ActiveTransparency uint8 `json:"active_transparency"`

	// Содержимое
	CurrentResponse string    `json:"current_response"`
	LastUpdateTime  time.Time `json:"last_update_time"`
	ResponseCount   int       `json:"response_count"`

	// Системные данные
	Hwnd uintptr `json:"-"` // Хендл окна Windows (не сериализуется)

	// Мьютекс для потокобезопасности
	Mutex sync.RWMutex `json:"-"`
}

// NewResponseWindowState создает новое состояние окна ответов
func NewResponseWindowState() *ResponseWindowState {
	return &ResponseWindowState{
		X:                  0,
		Y:                  0,
		Width:              300,
		Height:             200,
		Visible:            false,
		HasActiveContent:   false,
		IdleTransparency:   128,
		ActiveTransparency: 255,
		CurrentResponse:    "",
		LastUpdateTime:     time.Now(),
		ResponseCount:      0,
		Hwnd:               0,
	}
}

// UpdateResponse обновляет текущий ответ
func (s *ResponseWindowState) UpdateResponse(response string) {
	s.Mutex.Lock()
	defer s.Mutex.Unlock()

	s.CurrentResponse = response
	s.LastUpdateTime = time.Now()
	s.ResponseCount++
	s.HasActiveContent = len(response) > 0
}

// ClearResponse очищает текущий ответ
func (s *ResponseWindowState) ClearResponse() {
	s.Mutex.Lock()
	defer s.Mutex.Unlock()

	s.CurrentResponse = ""
	s.HasActiveContent = false
	s.LastUpdateTime = time.Now()
}

// GetCurrentResponse возвращает текущий ответ
func (s *ResponseWindowState) GetCurrentResponse() string {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	return s.CurrentResponse
}

// IsResponseActive возвращает true если есть активный ответ
func (s *ResponseWindowState) IsResponseActive() bool {
	s.Mutex.RLock()
	defer s.Mutex.RUnlock()
	return s.HasActiveContent
}
