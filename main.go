package main

import (
	"fmt"
	"log"
	"path/filepath"

	"mc-launcher/pkg/auth"
	"mc-launcher/pkg/launcher"
)

func main() {
	username := "Dmitry"
	versionID := "1.20.1" // Укажите нужную версию

	absPath, _ := filepath.Abs("./.minecraft")
	gameDir := absPath

	fmt.Printf("=== Go Minecraft Launcher ===\n")
	fmt.Printf("Игрок: %s\nВерсия: %s\nДиректория: %s\n\n", username, versionID, gameDir)

	// 1. Авторизация
	session := auth.GenerateOfflineSession(username)
	fmt.Printf("[1/4] Авторизация успешна. UUID: %s\n", session.UUID)

	// 2. Получение деталей версии
	fmt.Println("[2/4] Загрузка спецификации версии...")
	details, err := launcher.GetVersionDetails(versionID)
	if err != nil {
		log.Fatalf("Ошибка получения версии: %v", err)
	}

	// 3. Формирование очереди скачивания
	fmt.Println("[3/4] Проверка и скачивание файлов...")
	var downloadTasks []launcher.DownloadTask
	// Скачиваем assets (языки, звуки, текстуры и т.д.)
	if err := launcher.DownloadAssets(gameDir, details.AssetIndex); err != nil {
		log.Fatalf("Ошибка при скачивании assets: %v", err)
	}
	// Файл клиента (.jar)
	clientJarPath := filepath.Join(gameDir, "versions", versionID, versionID+".jar")
	downloadTasks = append(downloadTasks, launcher.DownloadTask{
		URL:  details.Downloads.Client.URL,
		Path: clientJarPath,
	})

	// Библиотеки
	for _, lib := range details.Libraries {
		if lib.Downloads.Artifact != nil {
			downloadTasks = append(downloadTasks, launcher.DownloadTask{
				URL:  lib.Downloads.Artifact.URL,
				Path: filepath.Join(gameDir, "libraries", lib.Downloads.Artifact.Path),
			})
		}
	}

	// Запуск скачивания в 10 параллельных потоков
	err = launcher.DownloadFiles(downloadTasks, 10)
	if err != nil {
		log.Fatalf("Ошибка при скачивании файлов: %v", err)
	}
	fmt.Println("    Все необходимые библиотеки скачаны!")

	// 4. Запуск игры
	fmt.Println("[4/4] Сборка аргументов и запуск Minecraft...")
	opts := launcher.LaunchOptions{
		GameDir: gameDir,
		Version: versionID,
		Session: session,
		Details: details,
	}

	if err := launcher.LaunchGame(opts); err != nil {
		log.Fatalf("Ошибка во время работы игры: %v", err)
	}
}
