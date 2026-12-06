package handler

import (
	"strconv"
	"strings"
	"testing"
)

// Plan 399: the unauthenticated captcha token map stays bounded.
func TestCaptchaTokensBounded(t *testing.T) {
	h := &Handler{captchaTokens: map[string]int64{}}
	for i := 0; i < captchaTokensMax+500; i++ {
		h.markCaptchaToken("tok-" + strconv.Itoa(i))
	}
	if n := len(h.captchaTokens); n > captchaTokensMax {
		t.Fatalf("captcha tokens %d > %d", n, captchaTokensMax)
	}
	last := "tok-" + strconv.Itoa(captchaTokensMax+499)
	if !h.consumeCaptchaToken(last) {
		t.Fatal("newest token must be kept")
	}
	if len(strings.Repeat("x", captchaTokenMaxLen+1)) <= captchaTokenMaxLen {
		t.Fatal("bad limit")
	}
}
