package ai

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

const (
	masterKeyBytes = 32
	nonceBytes     = 12
)

type keyVault struct {
	aead cipher.AEAD
}

type encryptedKey struct {
	ciphertext []byte
	nonce      []byte
}

func newKeyVault(path string) (*keyVault, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		material := make([]byte, masterKeyBytes)
		if _, err := rand.Read(material); err != nil {
			return nil, err
		}
		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			if _, writeErr := file.Write(material); writeErr != nil {
				file.Close()
				os.Remove(path)
				return nil, writeErr
			}
			if closeErr := file.Close(); closeErr != nil {
				return nil, closeErr
			}
		} else if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
	}
	material, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(material) != masterKeyBytes {
		return nil, errors.New("模型主密钥文件损坏")
	}
	block, err := aes.NewCipher(material)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	return &keyVault{aead: aead}, nil
}

func (v *keyVault) encrypt(plaintext string) (encryptedKey, error) {
	nonce := make([]byte, nonceBytes)
	if _, err := rand.Read(nonce); err != nil {
		return encryptedKey{}, err
	}
	ciphertext := v.aead.Seal(nil, nonce, []byte(plaintext), nil)
	return encryptedKey{ciphertext: ciphertext, nonce: nonce}, nil
}

func (v *keyVault) decrypt(ciphertext, nonce []byte) (string, error) {
	plaintext, err := v.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}
