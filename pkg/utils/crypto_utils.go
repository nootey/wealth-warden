package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"errors"
	"strconv"
)

const encryptionKeyBytes = 32

func newAEAD(key string) (cipher.AEAD, error) {
	raw, err := base64.StdEncoding.DecodeString(key)
	if err != nil || len(raw) != encryptionKeyBytes {
		return nil, errors.New("the encryption key must be 32 bytes in base64 (openssl rand -base64 32)")
	}
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}

// EncryptString binds the result to a purpose, such as the record it belongs to,
// so a copy in another record does not decrypt.
func EncryptString(key, plaintext, purpose string) (string, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(aead.Seal(nil, nil, []byte(plaintext), []byte(purpose))), nil //nolint:gosec // the AEAD adds a random nonce itself
}

func DecryptString(key, encrypted, purpose string) (string, error) {
	aead, err := newAEAD(key)
	if err != nil {
		return "", err
	}
	raw, err := base64.StdEncoding.DecodeString(encrypted)
	if err != nil {
		return "", err
	}
	plaintext, err := aead.Open(nil, nil, raw, []byte(purpose))
	if err != nil {
		return "", err
	}
	return string(plaintext), nil
}

func ReceiptScanKeyPurpose(userID int64) string {
	return "receipt_scan_api_key:" + strconv.FormatInt(userID, 10)
}

func VehicleValuationKeyPurpose(userID int64) string {
	return "vehicle_valuation_api_key:" + strconv.FormatInt(userID, 10)
}
