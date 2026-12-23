// Package secret sağlayıcı token'larını veritabanına yazmadan önce şifreler (AES-256-GCM).
package secret

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/sha256"
	"errors"
)

var ErrNoKey = errors.New("sunucuda ENCRYPTION_KEY tanımlı değil; token kaydedilemez")

// Box sıfır değeriyle anahtarsızdır: Seal ve Open ErrNoKey döndürür.
type Box struct{ aead cipher.AEAD }

func New(key string) (Box, error) {
	if key == "" {
		return Box{}, nil
	}
	if len(key) < 32 {
		return Box{}, errors.New("ENCRYPTION_KEY en az 32 karakter olmalı")
	}
	sum := sha256.Sum256([]byte(key))
	block, err := aes.NewCipher(sum[:])
	if err != nil {
		return Box{}, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	return Box{aead}, err
}

func (b Box) Ready() bool { return b.aead != nil }

func (b Box) Seal(plain string) ([]byte, error) {
	if !b.Ready() {
		return nil, ErrNoKey
	}
	return b.aead.Seal(nil, nil, []byte(plain), nil), nil
}

func (b Box) Open(sealed []byte) (string, error) {
	if len(sealed) == 0 {
		return "", nil
	}
	if !b.Ready() {
		return "", ErrNoKey
	}
	plain, err := b.aead.Open(nil, nil, sealed, nil)
	if err != nil {
		return "", errors.New("token çözülemedi; ENCRYPTION_KEY değişmiş olabilir, token'ı yeniden gir")
	}
	return string(plain), nil
}
