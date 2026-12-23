package config

import (
	"errors"
	"os"
)

type Config struct {
	DatabaseURL       string
	Port              string
	EncryptionKey     string // sağlayıcı token'larını şifreler
	AllowPrivatePages bool   // yalnızca yerel deneme: agent'lar localhost sayfalarını okuyabilir
	JinaURL           string // yalnızca yerel deneme: Jina yerine sahte servis; boşsa gerçek servis
}

func Load() (Config, error) {
	c := Config{
		DatabaseURL:       os.Getenv("DATABASE_URL"),
		Port:              os.Getenv("PORT"),
		EncryptionKey:     os.Getenv("ENCRYPTION_KEY"),
		AllowPrivatePages: os.Getenv("ALLOW_PRIVATE_PAGES") == "true",
		JinaURL:           os.Getenv("JINA_URL"),
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL tanımlı değil")
	}
	if c.Port == "" {
		c.Port = "8080"
	}
	return c, nil
}
