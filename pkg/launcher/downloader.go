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
	"sync"
)

type DownloadTask struct {
	URL  string
	Path string
}

// DownloadFiles скачивает список файлов параллельно в N потоков (workers)
func DownloadFiles(tasks []DownloadTask, maxConcurrent int) error {
	taskChan := make(chan DownloadTask, len(tasks))
	errChan := make(chan error, len(tasks))
	var wg sync.WaitGroup

	for i := 0; i < maxConcurrent; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for task := range taskChan {
				if err := downloadSingleFile(task.URL, task.Path); err != nil {
					errChan <- fmt.Errorf("ошибка скачивания %s: %w", task.URL, err)
				}
			}
		}()
	}

	for _, task := range tasks {
		taskChan <- task
	}
	close(taskChan)

	wg.Wait()
	close(errChan)

	// Проверяем, были ли ошибки
	if len(errChan) > 0 {
		return <-errChan
	}

	return nil
}

func downloadSingleFile(url, destPath string) error {
	// Если файл уже существует, пропускаем (для полноценной проверки можно добавить SHA1)
	if _, err := os.Stat(destPath); err == nil {
		return nil
	}

	if err := os.MkdirAll(filepath.Dir(destPath), 0755); err != nil {
		return err
	}

	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("сервер вернул статус: %s", resp.Status)
	}

	out, err := os.Create(destPath)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, resp.Body)
	return err
}

func DownloadNatives(gameDir, version string, libraries []Library) error {
	nativesDir := filepath.Join(gameDir, "versions", version, "natives")
	if err := os.MkdirAll(nativesDir, 0755); err != nil {
		return err
	}

	classifier := "natives-" + runtime.GOOS
	if runtime.GOOS == "windows" {
		classifier = "natives-windows"
	}

	for _, lib := range libraries {
		native, ok := lib.Downloads.Classifiers[classifier]
		if !ok || native == nil {
			continue
		}

		nativePath := filepath.Join(gameDir, "libraries", native.Path)
		if err := downloadSingleFile(native.URL, nativePath); err != nil {
			return fmt.Errorf("нативная библиотека %s: %w", lib.Name, err)
		}
		if err := extractNativeJar(nativePath, nativesDir); err != nil {
			return fmt.Errorf("распаковка нативной библиотеки %s: %w", lib.Name, err)
		}
	}

	return nil
}

func extractNativeJar(jarPath, targetDir string) error {
	r, err := zip.OpenReader(jarPath)
	if err != nil {
		return err
	}
	defer r.Close()

	for _, file := range r.File {
		if file.FileInfo().IsDir() || strings.HasPrefix(file.Name, "META-INF/") {
			continue
		}

		name := filepath.Base(file.Name)
		if name == "." || name == "" {
			continue
		}
		path := filepath.Join(targetDir, name)
		reader, err := file.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(path)
		if err != nil {
			reader.Close()
			return err
		}
		_, copyErr := io.Copy(out, reader)
		out.Close()
		reader.Close()
		if copyErr != nil {
			return copyErr
		}
	}

	return nil
}
