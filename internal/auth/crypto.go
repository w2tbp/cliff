package auth

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
)

const (
	transportAlgorithm = "X25519-HKDF-SHA256-AES-256-GCM"
	transportInfo      = "cliff-transport-v2"
	transportKeyBytes  = 32
	transportSaltBytes = 32
)

var errCryptoInvalid = errors.New("无法解密请求内容")

type transportEnvelope struct {
	V   int    `json:"v"`
	EPK string `json:"epk"`
	IV  string `json:"iv"`
	CT  string `json:"ct"`
}

// transportCrypto 持有进程级临时 X25519 密钥对，仅用于登录/注册/模型设置的请求体解密。
type transportCrypto struct {
	enabled   bool
	private   *ecdh.PrivateKey
	publicKey string
}

func newTransportCrypto(enabled bool) (*transportCrypto, error) {
	if !enabled {
		return &transportCrypto{}, nil
	}
	private, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	return &transportCrypto{
		enabled:   true,
		private:   private,
		publicKey: base64.StdEncoding.EncodeToString(private.PublicKey().Bytes()),
	}, nil
}

func (c *transportCrypto) Enabled() bool { return c.enabled }

func (c *transportCrypto) PublicKey() string { return c.publicKey }

func (c *transportCrypto) decrypt(epkBase64, ivBase64, ctBase64 string, aad []byte) ([]byte, error) {
	if !c.enabled {
		return nil, errCryptoInvalid
	}
	epk, err := decodeAnyBase64(epkBase64)
	if err != nil || len(epk) != transportKeyBytes {
		return nil, errCryptoInvalid
	}
	clientPublic, err := ecdh.X25519().NewPublicKey(epk)
	if err != nil {
		return nil, errCryptoInvalid
	}
	shared, err := c.private.ECDH(clientPublic)
	if err != nil || allZero(shared) {
		return nil, errCryptoInvalid
	}
	iv, err := decodeAnyBase64(ivBase64)
	if err != nil {
		return nil, errCryptoInvalid
	}
	ciphertext, err := decodeAnyBase64(ctBase64)
	if err != nil {
		return nil, errCryptoInvalid
	}
	key := hkdfSHA256(shared, make([]byte, transportSaltBytes), []byte(transportInfo), transportKeyBytes)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, errCryptoInvalid
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(iv) != gcm.NonceSize() {
		return nil, errCryptoInvalid
	}
	plain, err := gcm.Open(nil, iv, ciphertext, aad)
	if err != nil {
		return nil, errCryptoInvalid
	}
	return plain, nil
}

func hkdfSHA256(secret, salt, info []byte, length int) []byte {
	extract := hmac.New(sha256.New, salt)
	extract.Write(secret)
	prk := extract.Sum(nil)
	expand := hmac.New(sha256.New, prk)
	expand.Write(info)
	expand.Write([]byte{1})
	return expand.Sum(nil)[:length]
}

func allZero(value []byte) bool {
	for _, b := range value {
		if b != 0 {
			return false
		}
	}
	return true
}

func parseEnvelope(raw []byte) (transportEnvelope, bool) {
	var envelope transportEnvelope
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return transportEnvelope{}, false
	}
	if envelope.V != 2 || strings.TrimSpace(envelope.EPK) == "" ||
		strings.TrimSpace(envelope.IV) == "" || strings.TrimSpace(envelope.CT) == "" {
		return transportEnvelope{}, false
	}
	return envelope, true
}
