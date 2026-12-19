package aigateway

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
)

var ErrVault = errors.New("模型凭据不可用，请检查后端密钥卷")

// The key directory is a dedicated backend volume. Only an explicit first
// credential save may create a key. A read must never silently rotate it.
type Vault struct{ Directory string }

func (v Vault) aead(create bool) (cipher.AEAD, error) {
	path := filepath.Join(v.Directory, "master.key")
	key, err := os.ReadFile(path)
	if create && errors.Is(err, os.ErrNotExist) {
		if os.MkdirAll(v.Directory, 0700) != nil {
			return nil, ErrVault
		}
		key = make([]byte, 32)
		rand.Read(key)
		file, openErr := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if openErr != nil {
			return nil, ErrVault
		}
		_, err = file.Write(key)
		if err == nil {
			err = file.Sync()
		}
		if closeErr := file.Close(); closeErr != nil {
			return nil, ErrVault
		}
	}
	if err != nil || len(key) != 32 {
		return nil, ErrVault
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, ErrVault
	}
	return cipher.NewGCMWithRandomNonce(block)
}
func (v Vault) Seal(token, target string, first bool) ([]byte, error) {
	aead, err := v.aead(first)
	if err != nil {
		return nil, err
	}
	return aead.Seal(nil, nil, []byte(token), []byte(target)), nil
}
func (v Vault) Open(data []byte, target string) (string, error) {
	aead, err := v.aead(false)
	if err != nil {
		return "", err
	}
	token, err := aead.Open(nil, nil, data, []byte(target))
	if err != nil || len(token) == 0 {
		return "", ErrVault
	}
	return string(token), nil
}
