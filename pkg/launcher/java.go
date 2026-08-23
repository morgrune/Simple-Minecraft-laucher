package launcher

import (
	"archive/zip"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// RequiredJavaMajor возвращает нужную major-версию Java для версии Minecraft
func RequiredJavaMajor(mcVersion string) int {
	v := strings.ToLower(mcVersion)

	// 1.20.5+ и все снапшоты 24w/25w → Java 21
	if strings.HasPrefix(v, "1.20.5") || strings.HasPrefix(v, "1.20.6") ||
		strings.HasPrefix(v, "1.21") || strings.HasPrefix(v, "24w") || strings.HasPrefix(v, "25w") {
		return 21
	}

	// 1.17 → Java 16 (для простоты можно ставить 17)
	if strings.HasPrefix(v, "1.17") {
		return 17
	}

	// 1.18 – 1.20.4 → Java 17
	if strings.HasPrefix(v, "1.18") || strings.HasPrefix(v, "1.19") || strings.HasPrefix(v, "1.20") {
		return 17
	}

	// Всё что старше → Java 8
	return 8
}

// JavaPath возвращает путь к java.exe нужной версии
func JavaPath(gameDir string, major int) string {
	return filepath.Join(gameDir, "runtime", fmt.Sprintf("java-%d", major), "bin", "java.exe")
}

// EnsureJava проверяет наличие нужной Java и скачивает её при необходимости
func EnsureJava(gameDir string, major int, setStatus func(string)) (string, error) {
	javaExe := JavaPath(gameDir, major)

	// Уже есть
	if _, err := os.Stat(javaExe); err == nil {
		return javaExe, nil
	}

	setStatus(fmt.Sprintf("Скачивание Java %d...", major))

	if err := downloadAndExtractJava(gameDir, major, setStatus); err != nil {
		return "", err
	}

	// Проверяем ещё раз
	if _, err := os.Stat(javaExe); err != nil {
		return "", fmt.Errorf("после установки java.exe не найден: %s", javaExe)
	}

	return javaExe, nil
}

func downloadAndExtractJava(gameDir string, major int, setStatus func(string)) error {
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return fmt.Errorf("пока поддерживается только Windows x64")
	}

	// API Adoptium — отдаёт zip с JRE
	url := fmt.Sprintf(
		"https://api.adoptium.net/v3/binary/latest/%d/ga/windows/x64/jre/hotspot/normal/eclipse?project=jdk",
		major,
	)

	runtimeDir := filepath.Join(gameDir, "runtime")
	tempZip := filepath.Join(runtimeDir, fmt.Sprintf("java-%d.zip", major))
	targetDir := filepath.Join(runtimeDir, fmt.Sprintf("java-%d", major))

	if err := os.MkdirAll(runtimeDir, 0755); err != nil {
		return err
	}

	// Скачиваем
	setStatus(fmt.Sprintf("Загрузка Java %d (это может занять минуту)...", major))
	if err := downloadFile(url, tempZip); err != nil {
		return fmt.Errorf("ошибка скачивания Java: %w", err)
	}
	defer os.Remove(tempZip)

	// Распаковываем
	setStatus(fmt.Sprintf("Распаковка Java %d...", major))
	if err := unzipJava(tempZip, targetDir); err != nil {
		return fmt.Errorf("ошибка распаковки Java: %w", err)
	}

	return nil
}

func downloadFile(url, dest string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("сервер вернул %s", resp.Status)
	}

	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	return err
}

// unzipJava распаковывает zip и убирает лишнюю вложенную папку (jdk-xxx-jre → содержимое)
func unzipJava(zipPath, targetDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()

	// Temurin кладёт всё в одну корневую папку типа jdk-17.0.xx-jre
	// Нам нужно содержимое этой папки положить прямо в targetDir
	var topLevel string
	for _, f := range r.File {
		if !f.FileInfo().IsDir() {
			continue
		}
		parts := strings.Split(f.Name, "/")
		if len(parts) > 0 && parts[0] != "" {
			topLevel = parts[0]
			break
		}
	}

	for _, f := range r.File {
		// Убираем верхнюю папку из пути
		name := f.Name
		if topLevel != "" && strings.HasPrefix(name, topLevel+"/") {
			name = strings.TrimPrefix(name, topLevel+"/")
		}
		if name == "" {
			continue
		}

		path := filepath.Join(targetDir, name)

		if f.FileInfo().IsDir() {
			os.MkdirAll(path, 0755)
			continue
		}

		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}

		rc, err := f.Open()
		if err != nil {
			return err
		}

		out, err := os.Create(path)
		if err != nil {
			rc.Close()
			return err
		}

		_, err = io.Copy(out, rc)
		out.Close()
		rc.Close()
		if err != nil {
			return err
		}
	}

	return nil
}
