package launcher

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// AssetIndex — структура файла indexes/xxx.json
type AssetIndex struct {
	Objects        map[string]AssetObject `json:"objects"`
	MapToResources bool                   `json:"map_to_resources"`
}

type AssetObject struct {
	Hash string `json:"hash"`
	Size int64  `json:"size"`
}

// DownloadAssets скачивает asset index + все недостающие объекты
func DownloadAssets(gameDir string, assetIndexMeta AssetIndexMeta) error {
	return DownloadAssetsWithProgress(gameDir, assetIndexMeta, nil)
}

func DownloadAssetsWithProgress(gameDir string, assetIndexMeta AssetIndexMeta, progress DownloadProgress) error {
	indexesDir := filepath.Join(gameDir, "assets", "indexes")
	objectsDir := filepath.Join(gameDir, "assets", "objects")

	if err := os.MkdirAll(indexesDir, 0755); err != nil {
		return err
	}
	if err := os.MkdirAll(objectsDir, 0755); err != nil {
		return err
	}

	// 1. Скачиваем сам index
	indexPath := filepath.Join(indexesDir, assetIndexMeta.ID+".json")
	if err := downloadSingleFile(assetIndexMeta.URL, indexPath); err != nil {
		return fmt.Errorf("не удалось скачать asset index: %w", err)
	}

	// 2. Читаем index
	data, err := os.ReadFile(indexPath)
	if err != nil {
		return err
	}

	var index AssetIndex
	if err := json.Unmarshal(data, &index); err != nil {
		return fmt.Errorf("ошибка парсинга asset index: %w", err)
	}

	// 3. Формируем список задач на скачивание объектов
	var tasks []DownloadTask
	for _, obj := range index.Objects {
		// Путь: objects/ab/abcdef123...
		hash := obj.Hash
		if len(hash) < 2 {
			continue
		}
		objPath := filepath.Join(objectsDir, hash[:2], hash)

		// Если файл уже есть — пропускаем
		if _, err := os.Stat(objPath); err == nil {
			continue
		}

		url := fmt.Sprintf("https://resources.download.minecraft.net/%s/%s", hash[:2], hash)
		tasks = append(tasks, DownloadTask{
			URL:  url,
			Path: objPath,
		})
	}

	fmt.Printf("    Нужно скачать %d asset-файлов...\n", len(tasks))

	// 4. Скачиваем параллельно (8 потоков — можно увеличить)
	if len(tasks) > 0 {
		if err := DownloadFilesWithProgress(tasks, 16, progress); err != nil {
			return err
		}
	} else if progress != nil {
		progress(1, 1)
	}

	if index.MapToResources {
		if err := materializeVirtualAssets(gameDir, assetIndexMeta.ID, index.Objects); err != nil {
			return fmt.Errorf("подготовка legacy assets: %w", err)
		}
	}

	fmt.Println("    Assets скачаны!")
	return nil
}

func materializeVirtualAssets(gameDir, indexID string, objects map[string]AssetObject) error {
	virtualDir := filepath.Join(gameDir, "assets", "virtual", indexID)
	for name, object := range objects {
		if len(object.Hash) < 2 {
			continue
		}

		source := filepath.Join(gameDir, "assets", "objects", object.Hash[:2], object.Hash)
		target := filepath.Join(virtualDir, filepath.FromSlash(name))
		if _, err := os.Stat(target); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0755); err != nil {
			return err
		}

		if err := os.Link(source, target); err == nil {
			continue
		}

		if err := copyFile(source, target); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(source, target string) error {
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(target)
	if err != nil {
		return err
	}
	defer out.Close()

	_, err = io.Copy(out, in)
	return err
}
