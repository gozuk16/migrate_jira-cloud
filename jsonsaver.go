package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// JSONSaver はJSON保存を管理する構造体
type JSONSaver struct {
	outputDir string
}

// NewJSONSaver は新しいJSONSaverを作成
func NewJSONSaver(outputDir string) *JSONSaver {
	return &JSONSaver{outputDir: outputDir}
}

// SaveIssue は課題データをJSONファイルとして保存
func (js *JSONSaver) SaveIssue(data *IssueData) (string, error) {
	// ディレクトリ作成
	projectDir := filepath.Join(js.outputDir, data.Issue.Fields.Project.Key)
	if err := os.MkdirAll(projectDir, 0755); err != nil {
		return "", fmt.Errorf("JSONディレクトリ作成エラー: %w", err)
	}

	// JSON生成（メールアドレスは取り除く）
	jsonData, err := marshalWithoutEmails(data)
	if err != nil {
		return "", fmt.Errorf("JSONマーシャリングエラー: %w", err)
	}

	// ファイル保存
	outputPath := filepath.Join(projectDir, fmt.Sprintf("%s.json", data.Issue.Key))
	if err := os.WriteFile(outputPath, jsonData, 0644); err != nil {
		return "", fmt.Errorf("JSONファイル書き込みエラー: %w", err)
	}

	return outputPath, nil
}

// LoadIssue はJSONファイルから課題データを読み込み
func (js *JSONSaver) LoadIssue(jsonPath string) (*IssueData, error) {
	jsonData, err := os.ReadFile(jsonPath)
	if err != nil {
		return nil, fmt.Errorf("JSONファイル読み込みエラー: %w", err)
	}

	var data IssueData
	if err := json.Unmarshal(jsonData, &data); err != nil {
		return nil, fmt.Errorf("JSONパースエラー: %w", err)
	}

	return &data, nil
}

// emailAddressKey は JIRA のユーザーオブジェクトでメールアドレスを表すキー
const emailAddressKey = "emailAddress"

// marshalWithoutEmails は v を JSON にし、どの深さにある "emailAddress" キーも取り除く。
// 報告者・担当者・コメント・変更履歴・カスタムフィールドなどのユーザーをまとめて対象にする
func marshalWithoutEmails(v interface{}) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber() // 大きな数値の精度を落とさない
	var generic interface{}
	if err := dec.Decode(&generic); err != nil {
		return nil, err
	}
	removeEmailAddresses(generic)
	return json.MarshalIndent(generic, "", "  ")
}

// removeEmailAddresses は JSON の値から "emailAddress" キーを再帰的に取り除く
func removeEmailAddresses(v interface{}) {
	switch t := v.(type) {
	case map[string]interface{}:
		delete(t, emailAddressKey)
		for _, child := range t {
			removeEmailAddresses(child)
		}
	case []interface{}:
		for _, child := range t {
			removeEmailAddresses(child)
		}
	}
}
