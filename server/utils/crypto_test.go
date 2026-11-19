package utils

import (
	"encoding/base64"
	"strings"
	"testing"
)

// 32 字节密钥，AES-256。
const testKey = "01234567890123456789012345678901"

// 加解密必须能往返：这里出错意味着房东号码存进去就取不出来，
// 虚拟号绑定会永久失效。
func TestEncryptDecryptPhoneRoundTrip(t *testing.T) {
	phones := []string{
		"13812348000",
		"010-12345678",
		"", // 空串也要能往返，调用方不该为此特殊处理
		"+8613812348000",
	}

	for _, phone := range phones {
		cipherText, err := EncryptPhone(testKey, phone)
		if err != nil {
			t.Fatalf("EncryptPhone(%q) 报错: %v", phone, err)
		}
		got, err := DecryptPhone(testKey, cipherText)
		if err != nil {
			t.Fatalf("DecryptPhone 报错: %v", err)
		}
		if got != phone {
			t.Errorf("往返后 = %q, 期望 %q", got, phone)
		}
	}
}

// 相同号码两次加密结果必须不同。
// 否则从库里就能看出哪些房源是同一个房东，等于泄露了关联关系。
func TestEncryptPhoneIsNotDeterministic(t *testing.T) {
	const phone = "13812348000"
	first, err := EncryptPhone(testKey, phone)
	if err != nil {
		t.Fatal(err)
	}
	second, err := EncryptPhone(testKey, phone)
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Error("同一号码两次加密结果相同，随机 nonce 没生效")
	}

	// 密文里不能出现号码明文。
	if strings.Contains(first, phone) {
		t.Error("密文里出现了号码明文")
	}
}

// 换了密钥解不开，而且不能把 GCM 的内部错误透出去。
func TestDecryptPhoneWrongKey(t *testing.T) {
	cipherText, err := EncryptPhone(testKey, "13812348000")
	if err != nil {
		t.Fatal(err)
	}

	const wrongKey = "abcdefghijabcdefghijabcdefghijab"
	if _, err := DecryptPhone(wrongKey, cipherText); err == nil {
		t.Error("用错误密钥解密应当失败")
	}
}

// 密文被改过必须解密失败，不能返回一个被篡改的号码。
// 这是选 GCM 而不是 CBC 的理由：号码是用来拨打的，
// 被改成另一个号码比解不开更危险。
func TestDecryptPhoneDetectsTampering(t *testing.T) {
	cipherText, err := EncryptPhone(testKey, "13812348000")
	if err != nil {
		t.Fatal(err)
	}

	// 改掉密文最后一个字符。
	tampered := cipherText[:len(cipherText)-1]
	if cipherText[len(cipherText)-1] == 'A' {
		tampered += "B"
	} else {
		tampered += "A"
	}

	if _, err := DecryptPhone(testKey, tampered); err == nil {
		t.Error("篡改过的密文应当解密失败")
	}
}

// 非法输入不能 panic。
func TestDecryptPhoneRejectsMalformedInput(t *testing.T) {
	cases := []string{
		"",              // 空串
		"not-base64!!!", // 不是 base64
		"QUJD",          // 合法 base64 但长度不足 nonce
	}
	for _, input := range cases {
		if _, err := DecryptPhone(testKey, input); err == nil {
			t.Errorf("DecryptPhone(%q) 应当报错", input)
		}
	}
}

// 密钥长度不对必须报错，不能降级成不加密。
func TestEncryptPhoneRejectsBadKeyLength(t *testing.T) {
	for _, key := range []string{"", "short", strings.Repeat("x", 31)} {
		if _, err := EncryptPhone(key, "13812348000"); err == nil {
			t.Errorf("密钥长度 %d 应当报错", len(key))
		}
	}
}

func TestDecryptWXDataRejectsInvalidLengths(t *testing.T) {
	key := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	validIV := base64.StdEncoding.EncodeToString([]byte("0123456789abcdef"))
	cases := []struct{ data, iv string }{
		{base64.StdEncoding.EncodeToString([]byte("0123456789abcdef")), ""},
		{base64.StdEncoding.EncodeToString([]byte("short")), validIV},
		{"", validIV},
	}
	for _, tc := range cases {
		var dest map[string]interface{}
		if err := DecryptWXData(key, tc.data, tc.iv, &dest); err == nil {
			t.Fatal("invalid encrypted input accepted")
		}
	}
	if _, err := PKCS7UnPadding([]byte{1, 2, 2, 3}); err == nil {
		t.Fatal("invalid padding accepted")
	}
}
