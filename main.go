package main

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"mc-launcher/pkg/auth"
	"mc-launcher/pkg/launcher"
)

func main() {
	myApp := app.NewWithID("com.jesss.minecraftlauncher")
	myWindow := myApp.NewWindow("Go Minecraft Launcher")
	myWindow.Resize(fyne.NewSize(480, 480))
	myWindow.SetFixedSize(false)

	cfg := launcher.LoadConfig()

	// === Ник ===
	usernameEntry := widget.NewEntry()
	usernameEntry.SetPlaceHolder("Ник игрока")
	usernameEntry.SetText(cfg.Username)
	usernameEntry.OnChanged = func(text string) {
		cfg.Username = strings.TrimSpace(text)
		_ = cfg.Save()
	}

	// === Выбор версии ===
	versionSelect := widget.NewSelect([]string{"Загрузка списка версий..."}, nil)
	versionSelect.PlaceHolder = "Выберите версию"

	var allVersions []launcher.VersionMeta
	var latestRelease string
	var updateVersionList func()

	showSnapshotsCheck := widget.NewCheck("Показывать снапшоты", nil)
	showSnapshotsCheck.SetChecked(cfg.ShowSnapshots)

	showSnapshotsCheck.OnChanged = func(checked bool) {
		cfg.ShowSnapshots = checked
		_ = cfg.Save()
		if updateVersionList != nil {
			updateVersionList()
		}
	}

	updateVersionList = func() {
		var filtered []string
		for _, v := range allVersions {
			if showSnapshotsCheck.Checked {
				filtered = append(filtered, v.ID)
			} else if v.Type == "release" {
				filtered = append(filtered, v.ID)
			}
		}

		versionSelect.Options = filtered

		current := versionSelect.Selected
		found := false
		for _, id := range filtered {
			if id == current {
				found = true
				break
			}
		}

		if !found {
			// Пытаемся поставить последнюю выбранную версию
			if cfg.LastVersion != "" {
				for _, id := range filtered {
					if id == cfg.LastVersion {
						versionSelect.SetSelected(cfg.LastVersion)
						found = true
						break
					}
				}
			}
			if !found && latestRelease != "" {
				versionSelect.SetSelected(latestRelease)
			} else if !found && len(filtered) > 0 {
				versionSelect.SetSelected(filtered[0])
			}
		}
	}

	statusLabel := widget.NewLabel("Готов к запуску")
	statusLabel.Wrapping = fyne.TextWrapWord

	progress := widget.NewProgressBar()
	progress.Hide()

	var playBtn *widget.Button

	gameDir, _ := filepath.Abs("./.minecraft")

	updatePlayButton := func() {
		if playBtn == nil {
			return
		}
		versionID := versionSelect.Selected
		if versionID == "" || versionID == "Загрузка списка версий..." {
			playBtn.SetText("Играть")
			return
		}

		if isVersionInstalled(gameDir, versionID) {
			playBtn.SetText("Играть")
		} else {
			playBtn.SetText("Установить")
		}
	}

	versionSelect.OnChanged = func(string) {
		updatePlayButton()
	}

	// === Загрузка списка версий ===
	go func() {
		manifest, err := launcher.GetVersionManifest()
		if err != nil {
			fyne.Do(func() {
				statusLabel.SetText("Ошибка загрузки списка версий: " + err.Error())
			})
			return
		}
		time.Sleep(2500 * time.Millisecond)

		fyne.Do(func() {
			statusLabel.SetText("Игра запущена")
			updatePlayButton()
		})
		latestRelease = manifest.Latest.Release

		for _, v := range manifest.Versions {
			if v.Type == "release" || v.Type == "snapshot" {
				allVersions = append(allVersions, v)
			}
		}

		fyne.Do(func() {
			updateVersionList()
			statusLabel.SetText("Список версий загружен")
		})
	}()

	// === Кнопка "Играть" ===
	playBtn = widget.NewButton("Играть", func() {
		username := strings.TrimSpace(usernameEntry.Text)
		versionID := versionSelect.Selected

		if username == "" {
			statusLabel.SetText("Введите ник игрока")
			return
		}
		if versionID == "" || versionID == "Загрузка списка версий..." {
			statusLabel.SetText("Выберите версию")
			return
		}

		// Сохраняем настройки
		cfg.Username = username
		cfg.LastVersion = versionID
		_ = cfg.Save()

		playBtn.Disable()
		progress.Show()
		statusLabel.SetText("Запуск...")

		go func() {
			defer fyne.Do(func() {
				playBtn.Enable()
				progress.Hide()
			})
			// h
			err := launchGame(username, versionID, func(text string) {
				fyne.Do(func() {
					statusLabel.SetText(text)
				})
			}, func(value float64) {
				fyne.Do(func() {
					progress.SetValue(value)
				})
			})
			time.Sleep(5500 * time.Millisecond)
			fyne.Do(func() {
				if err != nil {
					statusLabel.SetText("Ошибка: " + err.Error())
					log.Println(err)
				} else {
					statusLabel.SetText("Игра запущена")
				}
			})
		}()
	})
	playBtn.Importance = widget.HighImportance

	// === Компоновка ===
	form := container.NewVBox(
		widget.NewLabel("Ник:"),
		usernameEntry,
		widget.NewLabel("Версия:"),
		versionSelect,
		showSnapshotsCheck,
		playBtn,
		progress,
		statusLabel,
	)

	content := container.NewPadded(form)
	myWindow.SetContent(content)
	myWindow.ShowAndRun()
}
func launchGame(username, versionID string, setStatus func(string), setProgress func(float64)) error {
	absPath, _ := filepath.Abs("./.minecraft")
	gameDir := absPath

	setStatus("[1/5] Авторизация...")
	session := auth.GenerateOfflineSession(username)

	setStatus("[2/5] Загрузка спецификации версии...")
	details, err := launcher.GetVersionDetails(versionID)
	if err != nil {
		return fmt.Errorf("получение версии: %w", err)
	}

	// === Новое: обеспечиваем нужную Java ===
	setStatus("[3/5] Проверка Java...")
	javaMajor := details.JavaVersion.MajorVersion
	if javaMajor == 0 {
		javaMajor = launcher.RequiredJavaMajor(versionID)
	}
	setProgress(0)
	javaPath, err := launcher.EnsureJavaWithProgress(gameDir, javaMajor, setStatus, func(completed, total int64) {
		if total > 0 {
			setProgress(float64(completed) / float64(total))
		}
	})
	if err != nil {
		return fmt.Errorf("Java %d: %w", javaMajor, err)
	}

	setStatus("[4/5] Проверка и скачивание файлов...")
	setProgress(0)

	if err := launcher.DownloadAssetsWithProgress(gameDir, details.AssetIndex, func(completed, total int64) {
		if total > 0 {
			setProgress(float64(completed) / float64(total))
		}
	}); err != nil {
		return fmt.Errorf("assets: %w", err)
	}

	var downloadTasks []launcher.DownloadTask

	clientJarPath := filepath.Join(gameDir, "versions", versionID, versionID+".jar")
	downloadTasks = append(downloadTasks, launcher.DownloadTask{
		URL:  details.Downloads.Client.URL,
		Path: clientJarPath,
	})

	for _, lib := range details.Libraries {
		if lib.Downloads.Artifact != nil {
			downloadTasks = append(downloadTasks, launcher.DownloadTask{
				URL:  lib.Downloads.Artifact.URL,
				Path: filepath.Join(gameDir, "libraries", lib.Downloads.Artifact.Path),
			})
		}
	}

	if err := launcher.DownloadFiles(downloadTasks, 12); err != nil {
		return fmt.Errorf("скачивание: %w", err)
	}

	if err := launcher.DownloadNatives(gameDir, versionID, details.Libraries); err != nil {
		return fmt.Errorf("natives: %w", err)
	}

	setStatus("[5/5] Запуск Minecraft...")

	opts := launcher.LaunchOptions{
		GameDir:  gameDir,
		Version:  versionID,
		Session:  session,
		Details:  details,
		JavaPath: javaPath, // ← передаём путь
	}

	return launcher.LaunchGame(opts)
}

// === функция для умной кноки установить\играть
func isVersionInstalled(gameDir, versionID string) bool {
	jarPath := filepath.Join(gameDir, "versions", versionID, versionID+".jar")
	_, err := os.Stat(jarPath)
	return err == nil
}
