package utils

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
)

// HashParts 把多段确定性文本以分隔符拼接后取 SHA-256 十六进制摘要，用于幂等键等内容寻址。
func HashParts(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "|")))
	return hex.EncodeToString(sum[:])
}
