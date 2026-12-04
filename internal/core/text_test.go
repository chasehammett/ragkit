package core

import (
	"errors"
	"strings"
	"testing"
)

func TestCheckText(t *testing.T) {
	ok := []string{"", "plain text\n\twith tabs", "Kīhei, 東京, Ελληνικά, emoji 🙂", strings.Repeat("a", 99) + "�"}
	for _, s := range ok {
		if err := CheckText(s); err != nil {
			t.Errorf("%q rejected: %v", s, err)
		}
	}
	bad := []string{"a\x00b", "\xff\xfe binary", strings.Repeat("�", 3) + "abc", "x\x01\x02\x03\x04"}
	for _, s := range bad {
		if err := CheckText(s); !errors.Is(err, ErrNotText) {
			t.Errorf("%q accepted (err %v)", s, err)
		}
	}
}
