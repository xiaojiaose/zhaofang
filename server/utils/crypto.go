package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/json"
	"errors"
)

func DecryptWXData(sessionKey, encryptedData, iv string, v interface{}) error {
	// Base64解码
	key, err := base64.StdEncoding.DecodeString(sessionKey)
	if err != nil {
		return err
	}
	cipherText, err := base64.StdEncoding.DecodeString(encryptedData)
	if err != nil {
		return err
	}
	ivBytes, err := base64.StdEncoding.DecodeString(iv)
	if err != nil {
		return err
	}

	// AES-128-CBC解密
	block, err := aes.NewCipher(key)
	if err != nil {
		return err
	}
	if len(ivBytes) != block.BlockSize() || len(cipherText) == 0 || len(cipherText)%block.BlockSize() != 0 {
		return errors.New("invalid encrypted data or IV length")
	}
	mode := cipher.NewCBCDecrypter(block, ivBytes)
	mode.CryptBlocks(cipherText, cipherText)

	// 去除填充
	cipherText, err = PKCS7UnPadding(cipherText)
	if err != nil {
		return err
	}

	// 解析JSON
	return json.Unmarshal(cipherText, v)
}

func PKCS7UnPadding(data []byte) ([]byte, error) {
	length := len(data)
	if length == 0 {
		return nil, errors.New("invalid data length")
	}
	unPadding := int(data[length-1])
	if unPadding == 0 || unPadding > aes.BlockSize || unPadding > length {
		return nil, errors.New("invalid padding size")
	}
	for _, b := range data[length-unPadding:] {
		if int(b) != unPadding {
			return nil, errors.New("invalid padding")
		}
	}
	return data[:(length - unPadding)], nil
}
