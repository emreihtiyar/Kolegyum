package config

import (
	"errors"
	"os"
)

type Config struct {
	DatabaseURL string
	Port        string
}

func Load() (Config, error) {
	c := Config{
		DatabaseURL: os.Getenv("DATABASE_URL"),
		Port:        os.Getenv("PORT"),
	}
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL tanımlı değil")
	}
	if c.Port == "" {
		c.Port = "8080"
	}
	return c, nil
}
