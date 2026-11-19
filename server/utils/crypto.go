package utils

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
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

// EncryptSensitive 用 AES-256-GCM 加密敏感个人信息，返回 base64 密文。
//
// 用 GCM 而不是上面微信那段的 CBC：GCM 带认证标签，密文被改过解密会直接报错。
// 对手机号来说，被篡改成另一个号码比解不开更危险（号码是用来拨打的）；
// 对姓名来说，被篡改会让实名核验的留痕失去意义。
//
// key 必须是 32 字节。随机 nonce 拼在密文前面，所以同一个明文每次加密
// 结果都不同——否则相同号码会产生相同密文，从库里就能看出哪些房源是同一个房东。
//
// 当前使用方：房东真实号码、房东对外电话、实名姓名。
func EncryptSensitive(key, plaintext string) (string, error) {
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return "", err
	}
	// Seal 的第一个参数是 dst，传 nonce 让密文直接追加在 nonce 后面。
	sealed := gcm.Seal(nonce, nonce, []byte(plaintext), nil)
	return base64.StdEncoding.EncodeToString(sealed), nil
}

// DecryptSensitive 解开 EncryptSensitive 产生的密文。
func DecryptSensitive(key, ciphertextBase64 string) (string, error) {
	raw, err := base64.StdEncoding.DecodeString(ciphertextBase64)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher([]byte(key))
	if err != nil {
		return "", err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return "", err
	}
	if len(raw) < gcm.NonceSize() {
		return "", errors.New("密文长度不合法")
	}
	nonce, sealed := raw[:gcm.NonceSize()], raw[gcm.NonceSize():]
	plaintext, err := gcm.Open(nil, nonce, sealed, nil)
	if err != nil {
		// 不包装原始错误：GCM 的认证失败信息对调用方没用，
		// 而且不该让调用方据此区分「密钥错」和「密文被改」。
		return "", errors.New("敏感信息解密失败")
	}
	return string(plaintext), nil
}

// EncryptPhone 加密手机号。EncryptSensitive 的薄封装，
// 保留是为了让调用点读起来是"加密号码"而不是泛泛的"加密敏感信息"。
func EncryptPhone(key, plaintext string) (string, error) {
	return EncryptSensitive(key, plaintext)
}

// DecryptPhone 解开 EncryptPhone 产生的密文。
func DecryptPhone(key, ciphertextBase64 string) (string, error) {
	return DecryptSensitive(key, ciphertextBase64)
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
