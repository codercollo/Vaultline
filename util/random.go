package util

import (
	"fmt"
	"math/rand"
	"strings"
	"time"
)

var rng = rand.New(rand.NewSource(time.Now().UnixNano()))

const alphabet = "abcdefghijklmnopqrstuvwxyz"

func RandomInt(min, max int64) int64 {
	return min + rng.Int63n(max-min+1)
}

func RandomString(n int) string {
	var sb strings.Builder
	k := len(alphabet)
	for i := 0; i < n; i++ {
		c := alphabet[rng.Intn(k)]
		sb.WriteByte(c)
	}
	return sb.String()
}

func RandomOwner() string {
	return RandomString(8)
}

func RandomEmail() string {
	return fmt.Sprintf("%s@vaultline.test", RandomString(10))
}

func RandomCurrency() string {
	currencies := []string{"USD", "EUR", "GBP", "KES"}
	return currencies[rng.Intn(len(currencies))]
}

func RandomAmount(minMinor, maxMinor int64) int64 {
	return RandomInt(minMinor, maxMinor)
}
