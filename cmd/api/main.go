//go:build windows

package main

import (
	"log"
	"os"

	"testtask/run"
)

func main() {
	log.Println("🚀 Запуск Transparent Screenshot Tool...")

	// Создаем приложение
	app := run.NewApp()

	// Инициализируем все компоненты
	if err := app.Initialize(); err != nil {
		log.Fatalf("❌ Ошибка инициализации приложения: %v", err)
	}

	// Настраиваем обработку паники
	defer func() {
		if r := recover(); r != nil {
			log.Printf("💥 Обнаружена паника: %v", r)
			app.Shutdown()
			os.Exit(1)
		}
	}()

	// Запускаем приложение
	if err := app.Run(); err != nil {
		log.Fatalf("❌ Ошибка запуска приложения: %v", err)
	}

	log.Println("👋 Приложение завершено")
}
