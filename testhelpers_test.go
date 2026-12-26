package main

import (
	"encoding/json"
	"net/http"
	"testing"
)

// encodeJSON はモックサーバーの応答を JSON で書き出す。
// 書き出せないとテストの前提が崩れるので、失敗はテストの失敗にする
func encodeJSON(t *testing.T, w http.ResponseWriter, v any) {
	if err := json.NewEncoder(w).Encode(v); err != nil {
		t.Errorf("モック応答のJSON書き出しに失敗: %v", err)
	}
}

// writeBody はモックサーバーの応答本文を書き出す。失敗はテストの失敗にする
func writeBody(t *testing.T, w http.ResponseWriter, body []byte) {
	if _, err := w.Write(body); err != nil {
		t.Errorf("モック応答の書き出しに失敗: %v", err)
	}
}
