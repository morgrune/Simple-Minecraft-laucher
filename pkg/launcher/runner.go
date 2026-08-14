package launcher

import (
	"fmt"
	"mc-launcher/pkg/auth"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

type LaunchOptions struct {
	GameDir string
	Version string
	Session *auth.Session
	Details *VersionDetails
}

func LaunchGame(opts LaunchOptions) error {
	// Ставим русский язык по умолчанию
	if err := ensureRussianLanguage(opts.GameDir); err != nil {
		return fmt.Errorf("не удалось установить язык: %w", err)
	}

	// 1. Собираем Classpath из основного client.jar и всех скачанных библиотек
	clientJar := filepath.Join(opts.GameDir, "versions", opts.Version, opts.Version+".jar")

	var classPathItems []string
	classPathItems = append(classPathItems, clientJar)

	for _, lib := range opts.Details.Libraries {
		if lib.Downloads.Artifact != nil {
			libPath := filepath.Join(opts.GameDir, "libraries", lib.Downloads.Artifact.Path)
			// Проверяем, существует ли файл библиотеки
			if _, err := os.Stat(libPath); err == nil {
				classPathItems = append(classPathItems, libPath)
			}
		}
	}

	cpDelimiter := ":"
	if runtime.GOOS == "windows" {
		cpDelimiter = ";"
	}
	classPath := strings.Join(classPathItems, cpDelimiter)

	// 2. Аргументы запуска Minecraft
	args := []string{
		"-Xmx2G", // Выделяем 2 ГБ ОЗУ
		"-Xms1G",
		"-Djava.library.path=" + filepath.Join(opts.GameDir, "versions", opts.Version, "natives"),
		"-cp", classPath,
		opts.Details.MainClass,
		"--username", opts.Session.Username,
		"--version", opts.Version,
		"--gameDir", opts.GameDir,
		"--assetsDir", filepath.Join(opts.GameDir, "assets"),
		"--assetIndex", opts.Details.AssetIndex.ID,
		"--uuid", opts.Session.UUID,
		"--accessToken", opts.Session.AccessToken,
		"--userType", "mojang",
	}

	fmt.Println("--> Запуск Java-процесса...")
	cmd := exec.Command("java", args...)
	cmd.Dir = opts.GameDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr

	// Запускаем процесс и не ждём его завершения
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("не удалось запустить Java: %w", err)
	}

	// Процесс успешно запущен — лаунчер может считать задачу выполненной
	return nil
}

// функция для русского языка подефолту
func ensureRussianLanguage(gameDir string) error {
	optionsPath := filepath.Join(gameDir, "options.txt")

	// Если файл уже есть — читаем и меняем только язык
	content := ""
	if data, err := os.ReadFile(optionsPath); err == nil {
		content = string(data)
	}

	lines := strings.Split(content, "\n")
	found := false
	for i, line := range lines {
		if strings.HasPrefix(strings.TrimSpace(line), "lang:") {
			lines[i] = "lang:ru_ru"
			found = true
			break
		}
	}

	if !found {
		// Добавляем в конец
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += "lang:ru_ru\n"
	} else {
		content = strings.Join(lines, "\n")
	}

	return os.WriteFile(optionsPath, []byte(content), 0644)
}
