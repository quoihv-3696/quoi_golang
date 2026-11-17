// Lệnh keygen sinh cặp khóa Ed25519 để ký access token và in hai dòng dán thẳng vào .env: JWT_PRIVATE_KEY (chỉ API giữ,
// bí mật) và JWT_PUBLIC_KEY (bên chỉ kiểm chữ ký như gateway dùng). Chạy: `make keygen`.
package main

import (
	"fmt"
	"os"

	"github.com/awesome-academy/quoi_golang/backend/internal/auth"
)

func main() {
	priv, pub, err := auth.GenerateKeyPair()
	if err != nil {
		fmt.Fprintln(os.Stderr, "keygen:", err)
		os.Exit(1)
	}
	fmt.Println("JWT_PRIVATE_KEY=" + auth.EncodePrivateKey(priv))
	fmt.Println("JWT_PUBLIC_KEY=" + auth.EncodePublicKey(pub))
}
