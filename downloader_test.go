package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/andygrunwald/go-jira/v2/cloud"
)

// TestDownloadAttachments はDownloadAttachmentsメソッドのテスト
func TestDownloadAttachments(t *testing.T) {
	tests := []struct {
		name               string
		issue              *cloud.Issue
		mockServerResponse string
		mockServerStatus   int
		wantErr            bool
		wantFileCount      int
	}{
		{
			name: "正常系: 添付ファイル1件のダウンロード成功",
			issue: &cloud.Issue{
				Key: "TEST-1",
				Fields: &cloud.IssueFields{
					Attachments: []*cloud.Attachment{
						{
							Filename: "test.txt",
							Content:  "", // モックサーバーのURLで上書き
						},
					},
				},
			},
			mockServerResponse: "test file content",
			mockServerStatus:   http.StatusOK,
			wantErr:            false,
			wantFileCount:      1,
		},
		{
			name: "正常系: 添付ファイル複数件のダウンロード",
			issue: &cloud.Issue{
				Key: "TEST-2",
				Fields: &cloud.IssueFields{
					Attachments: []*cloud.Attachment{
						{
							Filename: "file1.txt",
							Content:  "",
						},
						{
							Filename: "file2.jpg",
							Content:  "",
						},
					},
				},
			},
			mockServerResponse: "content",
			mockServerStatus:   http.StatusOK,
			wantErr:            false,
			wantFileCount:      2,
		},
		{
			name: "正常系: 添付ファイルが存在しない",
			issue: &cloud.Issue{
				Key: "TEST-3",
				Fields: &cloud.IssueFields{
					Attachments: nil,
				},
			},
			wantErr:       false,
			wantFileCount: 0,
		},
		{
			name: "正常系: Fieldsがnil",
			issue: &cloud.Issue{
				Key:    "TEST-4",
				Fields: nil,
			},
			wantErr:       false,
			wantFileCount: 0,
		},
		{
			name: "異常系: HTTPエラー（404）",
			issue: &cloud.Issue{
				Key: "TEST-5",
				Fields: &cloud.IssueFields{
					Attachments: []*cloud.Attachment{
						{
							Filename: "notfound.txt",
							Content:  "",
						},
					},
				},
			},
			mockServerStatus: http.StatusNotFound,
			wantErr:          true,
			wantFileCount:    0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 一時ディレクトリの作成
			tmpDir := t.TempDir()

			// モックHTTPサーバーの作成（添付ファイルがある場合のみ）
			if tt.issue.Fields != nil && tt.issue.Fields.Attachments != nil {
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					// Basic認証のチェック
					username, password, ok := r.BasicAuth()
					if !ok || username != "test@example.com" || password != "test-token" {
						w.WriteHeader(http.StatusUnauthorized)
						return
					}

					w.WriteHeader(tt.mockServerStatus)
					if tt.mockServerStatus == http.StatusOK {
						writeBody(t, w, []byte(tt.mockServerResponse))
					}
				}))
				defer server.Close()

				// 添付ファイルのURLをモックサーバーのURLに設定
				for i := range tt.issue.Fields.Attachments {
					tt.issue.Fields.Attachments[i].Content = server.URL
				}
			}

			// Downloaderの作成
			downloader := NewDownloader("test@example.com", "test-token")

			// ダウンロードの実行
			files, err := downloader.DownloadAttachments(tt.issue, tmpDir)

			// エラーチェック
			if tt.wantErr {
				if err == nil {
					t.Errorf("エラーが期待されましたが、nilが返されました")
				}
				return
			}

			if err != nil {
				t.Errorf("予期しないエラー: %v", err)
				return
			}

			// ファイル数のチェック
			if len(files) != tt.wantFileCount {
				t.Errorf("ダウンロードされたファイル数が期待と異なります。期待: %d, 実際: %d",
					tt.wantFileCount, len(files))
			}

			// ファイルの存在確認（添付ファイルがある場合）
			for _, filename := range files {
				filePath := filepath.Join(tmpDir, filename)
				if _, err := os.Stat(filePath); os.IsNotExist(err) {
					t.Errorf("ファイルが存在しません: %s", filePath)
				}
			}
		})
	}
}

// TestSanitizeFilename はsanitizeFilenameメソッドのテスト
func TestSanitizeFilename(t *testing.T) {
	downloader := NewDownloader("", "")

	tests := []struct {
		name     string
		filename string
		want     string
	}{
		{
			name:     "正常系: 通常のファイル名",
			filename: "test.txt",
			want:     "test.txt",
		},
		{
			name:     "パス区切り文字の置換（スラッシュ）",
			filename: "path/to/file.txt",
			want:     "path_to_file.txt",
		},
		{
			name:     "パス区切り文字の置換（バックスラッシュ）",
			filename: "path\\to\\file.txt",
			want:     "path_to_file.txt",
		},
		{
			name:     "危険な文字の置換（..）",
			filename: "../../../etc/passwd",
			want:     "______etc_passwd",
		},
		{
			name:     "コロンの置換",
			filename: "file:name.txt",
			want:     "file_name.txt",
		},
		{
			name:     "複数の特殊文字",
			filename: "path/../file:name\\test.txt",
			want:     "path___file_name_test.txt",
		},
		{
			// NFD形式（macOSのHFS+が生成）の濁点・半濁点をNFCに正規化する
			// "ガ" NFD = "カ"(U+30AB) + "゛"(U+3099), "ド" NFD = "ト"(U+30C8) + "゛"(U+3099)
			name:     "NFD形式の濁点カタカナをNFCに正規化",
			filename: "\u30AB\u3099\u30A4\u30C8\u3099.pdf",
			want:     "ガイド.pdf",
		},
		{
			// "パ" NFD = "ハ"(U+30CF) + "゜"(U+309A)
			name:     "NFD形式の半濁点カタカナをNFCに正規化",
			filename: "\u30CF\u309A\u30BD\u30B3\u30F3.pdf",
			want:     "パソコン.pdf",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := downloader.sanitizeFilename(tt.filename)
			if got != tt.want {
				t.Errorf("sanitizeFilename() = %q, want %q", got, tt.want)
			}
		})
	}
}

// TestIsImageFile はIsImageFile関数のテスト
func TestIsImageFile(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     bool
	}{
		{
			name:     "画像ファイル: PNG",
			filename: "image.png",
			want:     true,
		},
		{
			name:     "画像ファイル: JPG",
			filename: "photo.jpg",
			want:     true,
		},
		{
			name:     "画像ファイル: JPEG",
			filename: "photo.jpeg",
			want:     true,
		},
		{
			name:     "画像ファイル: GIF",
			filename: "animation.gif",
			want:     true,
		},
		{
			name:     "画像ファイル: SVG",
			filename: "icon.svg",
			want:     true,
		},
		{
			name:     "画像ファイル: WebP",
			filename: "modern.webp",
			want:     true,
		},
		{
			name:     "画像ファイル: BMP",
			filename: "bitmap.bmp",
			want:     true,
		},
		{
			name:     "画像ファイル: ICO",
			filename: "favicon.ico",
			want:     true,
		},
		{
			name:     "画像ファイル: 大文字拡張子",
			filename: "IMAGE.PNG",
			want:     true,
		},
		{
			name:     "非画像ファイル: TXT",
			filename: "document.txt",
			want:     false,
		},
		{
			name:     "非画像ファイル: PDF",
			filename: "document.pdf",
			want:     false,
		},
		{
			name:     "非画像ファイル: ZIP",
			filename: "archive.zip",
			want:     false,
		},
		{
			name:     "非画像ファイル: 拡張子なし",
			filename: "noextension",
			want:     false,
		},
		{
			name:     "非画像ファイル: 空文字列",
			filename: "",
			want:     false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := IsImageFile(tt.filename)
			if got != tt.want {
				t.Errorf("IsImageFile(%q) = %v, want %v", tt.filename, got, tt.want)
			}
		})
	}
}

// TestDownloadAttachmentsDirectoryCreation はディレクトリ作成のテスト
func TestDownloadAttachmentsDirectoryCreation(t *testing.T) {
	// 一時ディレクトリの作成
	tmpDir := t.TempDir()
	attachmentsDir := filepath.Join(tmpDir, "nested", "attachments", "dir")

	// モックHTTPサーバーの作成
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		writeBody(t, w, []byte("test content"))
	}))
	defer server.Close()

	// Downloaderの作成
	downloader := NewDownloader("test@example.com", "test-token")

	// テスト用のissue
	issue := &cloud.Issue{
		Key: "TEST-DIR",
		Fields: &cloud.IssueFields{
			Attachments: []*cloud.Attachment{
				{
					Filename: "test.txt",
					Content:  server.URL,
				},
			},
		},
	}

	// ダウンロードの実行
	_, err := downloader.DownloadAttachments(issue, attachmentsDir)
	if err != nil {
		t.Fatalf("予期しないエラー: %v", err)
	}

	// ディレクトリが作成されたことを確認
	if _, err := os.Stat(attachmentsDir); os.IsNotExist(err) {
		t.Errorf("ディレクトリが作成されていません: %s", attachmentsDir)
	}
}

// TestDownloadAttachmentsFileExists は既存ファイルが上書きされることをテスト
func TestDownloadAttachmentsFileExists(t *testing.T) {
	// 一時ディレクトリの作成
	tmpDir := t.TempDir()

	// 既存ファイルを作成（古い内容）
	existingFilePath := filepath.Join(tmpDir, "existing.txt")
	if err := os.WriteFile(existingFilePath, []byte("old content"), 0644); err != nil {
		t.Fatalf("既存ファイルの作成に失敗: %v", err)
	}

	// モックHTTPサーバーの作成（新しい内容を返す）
	serverCalled := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		serverCalled = true
		w.WriteHeader(http.StatusOK)
		writeBody(t, w, []byte("new content"))
	}))
	defer server.Close()

	// Downloaderの作成
	downloader := NewDownloader("test@example.com", "test-token")

	// テスト用のissue
	issue := &cloud.Issue{
		Key: "TEST-EXIST",
		Fields: &cloud.IssueFields{
			Attachments: []*cloud.Attachment{
				{
					Filename: "existing.txt",
					Content:  server.URL,
				},
			},
		},
	}

	// ダウンロードの実行
	files, err := downloader.DownloadAttachments(issue, tmpDir)
	if err != nil {
		t.Fatalf("予期しないエラー: %v", err)
	}

	// サーバーが呼ばれて上書きされたことを確認
	if !serverCalled {
		t.Error("既存ファイルがあってもサーバーが呼ばれるべきです（上書きダウンロード）")
	}

	// ファイル内容が新しい内容で上書きされていることを確認
	content, err := os.ReadFile(existingFilePath)
	if err != nil {
		t.Fatalf("ファイルの読み込みに失敗: %v", err)
	}
	if string(content) != "new content" {
		t.Errorf("ファイル内容が上書きされていません: got %q, want %q", string(content), "new content")
	}

	// ファイルリストに含まれることを確認
	if len(files) != 1 || files[0] != "existing.txt" {
		t.Errorf("ファイルリストが期待と異なります: %v", files)
	}
}

// TestSanitizeMarkdownFrontMatter はsanitizeMarkdownFrontMatter関数のテスト
func TestSanitizeMarkdownFrontMatter(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    string
		changed bool
	}{
		{
			name: "バッククオート付きtags",
			input: "---\ntitle: \"Test\"\ntags: [`test`, markdown]\n---\n# Body\n",
			want:  "---\ntitle: \"Test\"\ntags: [test, markdown]\n---\n# Body\n",
			changed: true,
		},
		{
			name: "バッククオートなしtags（変更なし）",
			input: "---\ntitle: \"Test\"\ntags: [test, markdown]\n---\n# Body\n",
			want:  "---\ntitle: \"Test\"\ntags: [test, markdown]\n---\n# Body\n",
			changed: false,
		},
		{
			name: "フロントマターなし（変更なし）",
			input: "# No Front Matter\nsome content\n",
			want:  "# No Front Matter\nsome content\n",
			changed: false,
		},
		{
			name: "tagsなしフロントマター（変更なし）",
			input: "---\ntitle: \"Test\"\n---\n# Body\n",
			want:  "---\ntitle: \"Test\"\n---\n# Body\n",
			changed: false,
		},
		{
			name: "複数バッククオート",
			input: "---\ntitle: \"Test\"\ntags: [`foo`, `bar`, baz]\n---\n# Body\n",
			want:  "---\ntitle: \"Test\"\ntags: [foo, bar, baz]\n---\n# Body\n",
			changed: true,
		},
		{
			name:    "---の前に1つの空行あり・バッククオートあり",
			input:   "\n---\ntitle: \"Test\"\ntags: [`test`, markdown]\n---\n# Body\n",
			want:    "---\ntitle: \"Test\"\ntags: [test, markdown]\n---\n# Body\n",
			changed: true,
		},
		{
			name:    "---の前に複数の空行あり・バッククオートあり",
			input:   "\n\n\n---\ntitle: \"Test\"\ntags: [`test`, markdown]\n---\n# Body\n",
			want:    "---\ntitle: \"Test\"\ntags: [test, markdown]\n---\n# Body\n",
			changed: true,
		},
		{
			name:    "---の前に空行あり・バッククオートなし（変更なし）",
			input:   "\n---\ntitle: \"Test\"\ntags: [test, markdown]\n---\n# Body\n",
			want:    "\n---\ntitle: \"Test\"\ntags: [test, markdown]\n---\n# Body\n",
			changed: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpDir := t.TempDir()
			filePath := filepath.Join(tmpDir, "test.md")
			if err := os.WriteFile(filePath, []byte(tt.input), 0644); err != nil {
				t.Fatalf("テストファイルの作成に失敗: %v", err)
			}

			if err := sanitizeMarkdownFrontMatter(filePath); err != nil {
				t.Fatalf("sanitizeMarkdownFrontMatter() error = %v", err)
			}

			got, err := os.ReadFile(filePath)
			if err != nil {
				t.Fatalf("ファイルの読み込みに失敗: %v", err)
			}

			if string(got) != tt.want {
				t.Errorf("sanitizeMarkdownFrontMatter() =\n%q\nwant\n%q", string(got), tt.want)
			}
		})
	}
}

func TestConvertCP932ToUTF8(t *testing.T) {
	tests := []struct {
		name     string
		input    []byte
		expected string
		converted bool
	}{
		{
			name:      "UTF-8はそのまま",
			input:     []byte("これはUTF-8のテキストです"),
			expected:  "これはUTF-8のテキストです",
			converted: false,
		},
		{
			name:      "CP932をUTF-8に変換",
			input:     []byte{0x82, 0xb1, 0x82, 0xea, 0x82, 0xcd, 0x83, 0x65, 0x83, 0x58, 0x83, 0x67}, // "これはテスト" in CP932
			expected:  "これはテスト",
			converted: true,
		},
		{
			name:      "ASCII文字のみ",
			input:     []byte("hello world"),
			expected:  "hello world",
			converted: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tmpFile, err := os.CreateTemp("", "cp932test_*.md")
			if err != nil {
				t.Fatal(err)
			}
			// 一時ファイルの後始末。失敗してもテスト結果に影響しない
			defer func() { _ = os.Remove(tmpFile.Name()) }()
			if _, err := tmpFile.Write(tt.input); err != nil {
				t.Fatal(err)
			}
			if err := tmpFile.Close(); err != nil {
				t.Fatal(err)
			}

			if err := convertCP932ToUTF8(tmpFile.Name()); err != nil {
				t.Fatalf("convertCP932ToUTF8() error = %v", err)
			}

			result, err := os.ReadFile(tmpFile.Name())
			if err != nil {
				t.Fatal(err)
			}
			if string(result) != tt.expected {
				t.Errorf("convertCP932ToUTF8() result = %q, want %q", string(result), tt.expected)
			}
		})
	}
}
