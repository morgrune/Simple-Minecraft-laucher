package auth

import (
	"crypto/md5"
	"encoding/hex"
	"fmt"
)

type Session struct {
	Username    string
	UUID        string
	AccessToken string
}

// GenerateOfflineSession создает оффлайн-сессию игрока
func GenerateOfflineSession(username string) *Session {
	hasher := md5.New()
	hasher.Write([]byte("OfflinePlayer:" + username))
	hexStr := hex.EncodeToString(hasher.Sum(nil))

	// Форматирование в каноничный UUID (8-4-4-4-12)
	uuid := fmt.Sprintf("%s-%s-%s-%s-%s",
		hexStr[0:8], hexStr[8:12], hexStr[12:16], hexStr[16:20], hexStr[20:32])

	return &Session{
		Username:    username,
		UUID:        uuid,
		AccessToken: "null",
	}
}
