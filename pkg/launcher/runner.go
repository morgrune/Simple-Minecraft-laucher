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
	GameDir   string
	Version   string
	Session   *auth.Session
	Details   *VersionDetails
	JavaPath  string
	DebugMode bool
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
	gameArgs := []string{
		"--username", opts.Session.Username,
		"--version", opts.Version,
		"--gameDir", opts.GameDir,
		"--assetsDir", filepath.Join(opts.GameDir, "assets"),
		"--assetIndex", opts.Details.AssetIndex.ID,
		"--uuid", opts.Session.UUID,
		"--accessToken", opts.Session.AccessToken,
		"--userType", "mojang",
	}
	if opts.Details.MinecraftArguments != "" {
		gameArgs = expandMinecraftArguments(opts.Details.MinecraftArguments, opts)
	}

	args := []string{
		"-Xmx2G", // Выделяем 2 ГБ ОЗУ
		"-Xms1G",
		"-Djava.library.path=" + filepath.Join(opts.GameDir, "versions", opts.Version, "natives"),
		"-cp", classPath,
		opts.Details.MainClass,
	}
	args = append(args, gameArgs...)

	javaBin := "java"
	if opts.JavaPath != "" {
		javaBin = opts.JavaPath
	}

	fmt.Println("--> Запуск Java-процесса:", javaBin)
	cmd := exec.Command(javaBin, args...)
	cmd.Dir = opts.GameDir
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	configureLaunchCommand(cmd, opts.DebugMode)

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("не удалось запустить Java: %w", err)
	}
	return nil

}

func expandMinecraftArguments(template string, opts LaunchOptions) []string {
	values := map[string]string{
		"${auth_player_name}": opts.Session.Username,
		"${auth_session}":     opts.Session.AccessToken,
		"${auth_uuid}":        opts.Session.UUID,
		"${version_name}":     opts.Version,
		"${game_directory}":   opts.GameDir,
		"${game_assets}":      filepath.Join(opts.GameDir, "assets"),
		"${user_type}":        "mojang",
	}

	arguments := strings.Fields(template)
	for i, argument := range arguments {
		if value, ok := values[argument]; ok {
			arguments[i] = value
		}
	}
	return arguments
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
			lines[i] = "lang:ru_RU"
			found = true
			break
		}
	}

	if !found {
		// Добавляем в конец
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += "\n"
		}
		content += "lang:ru_RU\n"
	} else {
		content = strings.Join(lines, "\n")
	}

	return os.WriteFile(optionsPath, []byte(content), 0644)
}
