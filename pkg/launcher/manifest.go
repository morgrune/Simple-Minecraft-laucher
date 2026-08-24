package launcher

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
)

const ManifestURL = "https://launchermeta.mojang.com/mc/game/version_manifest_v2.json"

type VersionManifest struct {
	Latest   LatestVersions `json:"latest"`
	Versions []VersionMeta  `json:"versions"`
}

type LatestVersions struct {
	Release  string `json:"release"`
	Snapshot string `json:"snapshot"`
}

type VersionMeta struct {
	ID   string `json:"id"`
	URL  string `json:"url"`
	Type string `json:"type"`
}

// Структура конкретного файла версии (1.20.1.json)
type VersionDetails struct {
	ID                 string         `json:"id"`
	MainClass          string         `json:"mainClass"`
	MinecraftArguments string         `json:"minecraftArguments"`
	JavaVersion        JavaVersion    `json:"javaVersion"`
	Downloads          Downloads      `json:"downloads"`
	Libraries          []Library      `json:"libraries"`
	AssetIndex         AssetIndexMeta `json:"assetIndex"`
}

type JavaVersion struct {
	MajorVersion int `json:"majorVersion"`
}

type Downloads struct {
	Client DownloadInfo `json:"client"`
}

type DownloadInfo struct {
	Path string `json:"path"`
	SHA1 string `json:"sha1"`
	Size int64  `json:"size"`
	URL  string `json:"url"`
}

type Library struct {
	Name      string       `json:"name"`
	Downloads LibDownloads `json:"downloads"`
}

type LibDownloads struct {
	Artifact    *DownloadInfo            `json:"artifact"`
	Classifiers map[string]*DownloadInfo `json:"classifiers"`
}

type AssetIndexMeta struct {
	ID  string `json:"id"`
	URL string `json:"url"`
}

// GetVersionDetails получает подробную информацию о выбранной версии
func GetVersionDetails(versionID string) (*VersionDetails, error) {
	gameDir, _ := filepath.Abs("./.minecraft")
	localPath := filepath.Join(gameDir, "versions", versionID, versionID+".json")
	if details, err := readVersionDetails(localPath); err == nil {
		return details, nil
	}

	manifest, err := fetchVersionManifest()
	if err != nil {
		return nil, fmt.Errorf("ошибка загрузки манифеста: %w", err)
	}

	var targetURL string
	for _, v := range manifest.Versions {
		if v.ID == versionID {
			targetURL = v.URL
			break
		}
	}
	if targetURL == "" {
		return nil, fmt.Errorf("версия %s не найдена", versionID)
	}

	vResp, err := http.Get(targetURL)
	if err != nil {
		return nil, fmt.Errorf("ошибка загрузки JSON версии: %w", err)
	}
	defer vResp.Body.Close()
	if vResp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("сервер вернул статус: %s", vResp.Status)
	}

	var details VersionDetails
	if err := json.NewDecoder(vResp.Body).Decode(&details); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(localPath), 0755); err == nil {
		data, _ := json.MarshalIndent(details, "", "  ")
		_ = os.WriteFile(localPath, data, 0644)
	}
	return &details, nil
}

// GetVersionManifest загружает список всех версий
func GetVersionManifest(gameDir string) (*VersionManifest, error) {
	manifest, err := fetchVersionManifest()
	if err != nil {
		if localManifest, localErr := GetLocalVersionManifest(gameDir); localErr == nil {
			return localManifest, nil
		}
		cachePath := filepath.Join(gameDir, "version_manifest_v2.json")
		if cachedManifest, cacheErr := readVersionManifest(cachePath); cacheErr == nil {
			return cachedManifest, nil
		}
		return nil, fmt.Errorf("ошибка загрузки манифеста: %w", err)
	}
	cachePath := filepath.Join(gameDir, "version_manifest_v2.json")
	if data, marshalErr := json.MarshalIndent(manifest, "", "  "); marshalErr == nil {
		_ = os.WriteFile(cachePath, data, 0644)
	}
	return manifest, nil
}

func fetchVersionManifest() (*VersionManifest, error) {
	resp, err := http.Get(ManifestURL)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("сервер вернул статус: %s", resp.Status)
	}
	var manifest VersionManifest
	if err := json.NewDecoder(resp.Body).Decode(&manifest); err != nil {
		return nil, err
	}
	return &manifest, nil
}

// GetLocalVersionManifest строит список из уже установленных версий.
func GetLocalVersionManifest(gameDir string) (*VersionManifest, error) {
	versionsDir := filepath.Join(gameDir, "versions")
	entries, err := os.ReadDir(versionsDir)
	if err != nil {
		return nil, fmt.Errorf("ошибка загрузки манифеста: %w", err)
	}
	manifest := &VersionManifest{}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		versionID := entry.Name()
		jarPath := filepath.Join(versionsDir, versionID, versionID+".jar")
		jsonPath := filepath.Join(versionsDir, versionID, versionID+".json")
		if _, jarErr := os.Stat(jarPath); jarErr == nil {
			versionType := "release"
			if _, jsonErr := os.Stat(jsonPath); jsonErr != nil {
				continue
			}
			manifest.Versions = append(manifest.Versions, VersionMeta{ID: versionID, Type: versionType})
		}
	}
	if len(manifest.Versions) == 0 {
		return nil, fmt.Errorf("ошибка загрузки манифеста: установленные версии не найдены")
	}
	return manifest, nil
}

func readVersionDetails(path string) (*VersionDetails, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var details VersionDetails
	if err := json.Unmarshal(data, &details); err != nil {
		return nil, err
	}
	return &details, nil
}

func readVersionManifest(path string) (*VersionManifest, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var manifest VersionManifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		return nil, err
	}
	return &manifest, nil
}
