package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"mc-launcher/pkg/auth"
	"mc-launcher/pkg/launcher"
)

//go:embed mineIcon.png
var appIcon []byte

func main() {
	myApp := app.NewWithID("com.jesss.minecraftlauncher")
	myApp.SetIcon(fyne.NewStaticResource("mineIcon.png", appIcon))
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
	versionSelect := newVersionDropdown([]string{"Загрузка списка версий..."})
	versionSelect.PlaceHolder = "Выберите версию"

	var allVersions []launcher.VersionMeta
	var latestRelease string
	var updateVersionList func()
	gameDir, _ := filepath.Abs("./.minecraft")

	showSnapshotsCheck := widget.NewCheck("Показывать снапшоты", nil)
	showSnapshotsCheck.SetChecked(cfg.ShowSnapshots)

	showSnapshotsCheck.OnChanged = func(checked bool) {
		cfg.ShowSnapshots = checked
		_ = cfg.Save()
		if updateVersionList != nil {
			updateVersionList()
		}
	}

	debugModeCheck := widget.NewCheck("Режим отладки", nil)
	debugModeCheck.SetChecked(cfg.DebugMode)
	debugModeCheck.OnChanged = func(checked bool) {
		cfg.DebugMode = checked
		_ = cfg.Save()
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

		sort.SliceStable(filtered, func(i, j int) bool {
			return isVersionInstalled(gameDir, filtered[i]) && !isVersionInstalled(gameDir, filtered[j])
		})
		displayOptions := make([]string, len(filtered))
		for i, versionID := range filtered {
			displayOptions[i] = versionID
			if isVersionInstalled(gameDir, versionID) {
				displayOptions[i] += " (установлена)"
			}
		}

		versionSelect.SetOptions(filtered)
		versionSelect.SetDisplayOptions(displayOptions)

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
			err := launchGame(username, versionID, cfg.DebugMode, func(text string) {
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
		debugModeCheck,
		playBtn,
		progress,
		statusLabel,
	)

	content := container.NewPadded(form)
	myWindow.SetContent(content)
	myWindow.ShowAndRun()
}

type versionDropdown struct {
	widget.BaseWidget
	button      *widget.Button
	Options     []string
	display     []string
	Selected    string
	PlaceHolder string
	OnChanged   func(string)
	popup       *widget.PopUp
}

func newVersionDropdown(options []string) *versionDropdown {
	dropdown := &versionDropdown{Options: options, PlaceHolder: "Выберите версию"}
	dropdown.button = widget.NewButton(dropdown.PlaceHolder, dropdown.showPopup)
	dropdown.button.Alignment = widget.ButtonAlignLeading
	dropdown.ExtendBaseWidget(dropdown)
	return dropdown
}

func (d *versionDropdown) CreateRenderer() fyne.WidgetRenderer {
	return widget.NewSimpleRenderer(d.button)
}

func (d *versionDropdown) SetOptions(options []string) {
	d.Options = options
	d.display = append([]string(nil), options...)
	if d.Selected != "" {
		found := false
		for _, option := range options {
			if option == d.Selected {
				found = true
				break
			}
		}
		if !found {
			d.Selected = ""
		}
	}
	d.updateButton()
}

func (d *versionDropdown) SetDisplayOptions(options []string) {
	if len(options) != len(d.Options) {
		return
	}
	d.display = options
}

func (d *versionDropdown) SetSelected(text string) {
	for _, option := range d.Options {
		if option == text {
			d.Selected = text
			d.updateButton()
			if d.OnChanged != nil {
				d.OnChanged(text)
			}
			return
		}
	}
}

func (d *versionDropdown) updateButton() {
	text := d.Selected
	if text == "" {
		text = d.PlaceHolder
	}
	d.button.SetText(text)
}

func (d *versionDropdown) showPopup() {
	if len(d.Options) == 0 {
		return
	}

	list := widget.NewList(
		func() int { return len(d.Options) },
		func() fyne.CanvasObject { return widget.NewLabel("") },
		func(id widget.ListItemID, item fyne.CanvasObject) {
			item.(*widget.Label).SetText(d.display[id])
		},
	)
	list.OnSelected = func(id widget.ListItemID) {
		if id >= 0 && id < len(d.Options) {
			d.Selected = d.Options[id]
			d.updateButton()
			if d.OnChanged != nil {
				d.OnChanged(d.Selected)
			}
		}
		if d.popup != nil {
			d.popup.Hide()
			d.popup = nil
		}
	}
	content := newFixedHeightList(list, d.Size().Width, 280)
	canvas := fyne.CurrentApp().Driver().CanvasForObject(d)
	if canvas == nil {
		return
	}

	d.popup = widget.NewPopUp(content, canvas)
	position := fyne.CurrentApp().Driver().AbsolutePositionForObject(d)
	position.Y += d.Size().Height
	d.popup.ShowAtPosition(position)
	d.popup.Resize(fyne.NewSize(d.Size().Width, 280))
}

type fixedHeightList struct {
	widget.BaseWidget
	list   *widget.List
	width  float32
	height float32
}

func newFixedHeightList(list *widget.List, width, height float32) *fixedHeightList {
	content := &fixedHeightList{list: list, width: width, height: height}
	content.ExtendBaseWidget(content)
	return content
}

func (c *fixedHeightList) CreateRenderer() fyne.WidgetRenderer {
	return &fixedHeightListRenderer{content: c}
}

type fixedHeightListRenderer struct {
	content *fixedHeightList
}

func (r *fixedHeightListRenderer) Objects() []fyne.CanvasObject {
	return []fyne.CanvasObject{r.content.list}
}

func (r *fixedHeightListRenderer) Layout(size fyne.Size) {
	r.content.list.Resize(size)
}

func (r *fixedHeightListRenderer) MinSize() fyne.Size {
	return fyne.NewSize(r.content.width, r.content.height)
}

func (r *fixedHeightListRenderer) Refresh() {
	r.content.list.Refresh()
}

func (r *fixedHeightListRenderer) Destroy() {}

func launchGame(username, versionID string, debugMode bool, setStatus func(string), setProgress func(float64)) error {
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
		GameDir:   gameDir,
		Version:   versionID,
		Session:   session,
		Details:   details,
		JavaPath:  javaPath, // ← передаём путь
		DebugMode: debugMode,
	}

	return launcher.LaunchGame(opts)
}

// === функция для умной кноки установить\играть
func isVersionInstalled(gameDir, versionID string) bool {
	jarPath := filepath.Join(gameDir, "versions", versionID, versionID+".jar")
	_, err := os.Stat(jarPath)
	return err == nil
}
