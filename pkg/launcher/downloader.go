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
	"sync/atomic"
)

type DownloadTask struct {
	URL  string
	Path string
}

type DownloadProgress func(completed, total int64)

// DownloadFiles скачивает список файлов параллельно в N потоков (workers)
func DownloadFiles(tasks []DownloadTask, maxConcurrent int) error {
	return DownloadFilesWithProgress(tasks, maxConcurrent, nil)
}

func DownloadFilesWithProgress(tasks []DownloadTask, maxConcurrent int, progress DownloadProgress) error {
	taskChan := make(chan DownloadTask, len(tasks))
	errChan := make(chan error, len(tasks))
	var wg sync.WaitGroup
	var completed int64

	for i := 0; i < maxConcurrent; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for task := range taskChan {
				if err := downloadSingleFile(task.URL, task.Path); err != nil {
					errChan <- fmt.Errorf("ошибка скачивания %s: %w", task.URL, err)
				} else if progress != nil {
					current := atomic.AddInt64(&completed, 1)
					progress(current, int64(len(tasks)))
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
	return downloadFileWithProgress(url, destPath, nil)
}

func downloadFileWithProgress(url, destPath string, progress DownloadProgress) error {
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

	if progress == nil || resp.ContentLength <= 0 {
		_, err = io.Copy(out, resp.Body)
		return err
	}

	reader := &progressReader{reader: resp.Body, total: resp.ContentLength, progress: progress}
	_, err = io.Copy(out, reader)
	return err
}

type progressReader struct {
	reader   io.Reader
	total    int64
	read     int64
	progress DownloadProgress
}

func (r *progressReader) Read(buffer []byte) (int, error) {
	n, err := r.reader.Read(buffer)
	r.read += int64(n)
	r.progress(r.read, r.total)
	return n, err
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
