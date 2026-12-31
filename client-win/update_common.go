// SPDX-License-Identifier: GPL-3.0-or-later
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"strings"
)

func sha256File(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return strings.ToLower(hex.EncodeToString(h.Sum(nil))), nil
}

func sha256Bytes(data []byte) string {
	sum := sha256.Sum256(data)
	return strings.ToLower(hex.EncodeToString(sum[:]))
}

func needsSelfUpdate(localSHA, remoteSHA string) bool {
	l := strings.ToLower(strings.TrimSpace(localSHA))
	r := strings.ToLower(strings.TrimSpace(remoteSHA))
	return len(r) == 64 && l != "" && l != r
}
