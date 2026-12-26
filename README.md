# migrate_jira-cloud

Jira Cloud の課題をMarkdown形式で抽出し、Hugo等の静的サイトジェネレーターで使用可能な形式に変換するツールです。

## 機能

### 基本機能
- **課題の取得**: Jira Cloud REST API を使用して課題情報を取得
- **Markdown変換**: 課題をMarkdown形式に変換
- **添付ファイルのダウンロード**: 課題に含まれる添付ファイルを自動的にダウンロード
- **Front Matter**: Hugo形式のFront Matter（TOML）を生成
- **JSON保存**: APIレスポンスをJSONファイルとして保存（オフライン変換用）
- **オフライン変換**: 保存したJSONファイルからMarkdownを生成（APIアクセス不要）

### 課題情報の表示
- 課題キー、タイプ、ステータス、優先度
- 担当者、報告者、作成日、更新日
- 期限、ラベル、親課題
- 時間管理フィールド（初期見積り、作業時間、残り時間）
- 解決状況

### 関連情報の表示
- **サブタスク**: 子課題を独立したセクションで表示
- **関連リンク**: 親課題や関連課題をMarkdownリンク形式で表示
- **開発情報**（GitHub/Bitbucket統合）:
  - プルリクエスト情報（PR名、作成者、ブランチ、状態）
  - ブランチ情報とURL

### テキスト変換
- **JIRA記法 → Markdown**: 見出し、リスト、太字、斜体等を自動変換
- **ユーザーメンション**: JIRA形式のメンション（`[~accountid:xxx]`）をHTML形式に変換
- **テーブル抽出**: JIRA形式のテーブルを独立したセクションで抽出

### ビジュアル機能
- **パンくずナビゲーション**: プロジェクト → 課題の階層を表示
- **課題タイプアイコン**: 課題タイプごとに絵文字を表示（Epic 🟣、Story 📗等）
- **コメントのアバター**: 投稿者のアバターを次の順で決める（詳しくは「[アバター](#アバター)」）
  1. Gravatar に画像があれば Gravatar の URL
  2. なければ JIRA のアバター画像をダウンロードしてサイトに置く
  3. どちらもだめなら、テーマが名前の頭文字を丸に入れて表示する

## セットアップ

### 前提条件
- Go 1.24.0以上
- Jira Cloud インスタンスへのアクセス（APIトークン）

### インストール

```bash
go build -o migJira
```

### 設定

`config.toml` ファイルで以下を設定します：

```toml
[jira]
host = "https://your-domain.atlassian.net"
email = "your-email@example.com"
api_token = "your-api-token"

[output]
markdown_dir = "./output/markdown"
attachments_dir = "./output/attachments"
json_dir = "./output/json"  # 空の場合はJSON保存をスキップ

[display]
hidden_custom_fields = ["customfield_10015", "customfield_10019"]

[development]
enabled = false
application_type = "github"  # or "bitbucket", "stash"
```

課題の取得がすべて 404 になる場合は、認証の失敗を疑ってください。JIRA は認証に失敗したリクエストを匿名として扱うため、課題の取得は 401 ではなく 404 に見えます。同じ認証情報で `GET /rest/api/3/myself` を呼んで 401 なら認証の失敗なので、`email` を確認し、`api_token` を作り直してください。

## 使用方法

### 単一課題の取得

```bash
./migJira get <ISSUE-KEY>
```

### プロジェクトの全課題を取得

```bash
./migJira project <PROJECT-KEY>
```

### JQL検索で課題を取得

```bash
./migJira search "project = TEST AND type = Task"
```

### JSONからMarkdownを生成（オフライン変換）

`json_dir` を設定している場合、`issue` や `search` コマンド実行時にAPIレスポンスがJSONファイルとして保存されます。
保存したJSONファイルからMarkdownを再生成するには `convert` コマンドを使用します。

```bash
# 単一のJSONファイルを変換
./migJira convert -i output/json/PROJECT/ISSUE-1.json

# ディレクトリ内のすべてのJSONファイルを変換
./migJira convert -i output/json/PROJECT/

# 出力先を指定
./migJira convert -i output/json/ -o ./markdown-output/
```

**ユースケース**:
- Markdown出力フォーマットを変更した後に再変換
- APIアクセスなしでのバッチ処理
- 課題データのバックアップと復元

## アバター

コメントの投稿者のアバター（`{{< comment icon="…" >}}` の `icon`）は、移行のときに次の順で決めます。Atlassian のアバター URL は、ログインしないと見えないことがあるので直接は使いません。

1. **Gravatar**: API で投稿者のメールアドレスを取得できたら、その SHA-256 ハッシュで `https://gravatar.com/avatar/<hash>?d=404` を確かめます。画像があれば Gravatar の URL（`?s=48&d=404`）を `icon` に書きます。画像はダウンロードしません。
2. **ダウンロード**: Gravatar に画像がない、またはメールアドレスを取得できないときは、JIRA のアバター画像（48×48）を `static_dir/avatars/<accountId>.<拡張子>` にダウンロードし、`icon="avatars/…"` と書きます。認証情報は JIRA サイト自身への要求にだけ付けます。PNG・JPEG・GIF・WebP 以外（SVG や HTML）と 1 MiB を超えるものは受け付けません。`static_dir` が未設定のときはダウンロードしません。
3. **頭文字**: どちらもできなければ `icon` を書きません。テーマ（hugo-theme-issues）が名前の頭文字を丸に入れて表示します。Gravatar やダウンロードした画像を読み込めなかったときも、テーマが頭文字に切り替えます。

決めた結果は accountId ごとに `avatar_cache.json`（設定ファイルと同じディレクトリ）に保存します。`issue`・`search` コマンドは実行ごとに 1 回決め直し、`convert` コマンドはキャッシュにないアカウントだけを決めます。Gravatar を確かめられなかったとき（429 や 5xx、タイムアウト）は、前回の結果があればそれを使い、なければダウンロードした画像をその実行でだけ使います（キャッシュには残さないので、次の実行で確かめ直します）。

JSON にはメールアドレスを保存しないので、`convert` は Gravatar の有無を `avatar_cache.json` から引きます。キャッシュのない環境（別のマシンなど）で `convert` すると、Gravatar のあるユーザーも 2. のダウンロードになります。`avatar_cache.json` も一緒に移すか、`issue`・`search` で取り直してください。

`static_dir/avatars` は、添付ファイルと同じく Hugo サイトの `static/` にコピーしてください。

### メールアドレスの扱い

- メールアドレスは Gravatar のハッシュを計算するためだけに使い、ログ・キャッシュ・JSON には書き出しません。`json_dir` に保存する JSON からは `emailAddress` キーを取り除きます。コメント本文やカスタムフィールドの文字列に書かれたメールアドレスは対象外です。
- Gravatar の URL にはメールアドレスの SHA-256 ハッシュが含まれ、生成したサイトに載ります。ハッシュからメールアドレスを直接は戻せませんが、社内のアドレスのように形が推測しやすい場合は、候補を総当たりして突き合わせられます。サイトを公開する範囲に注意してください。
- JIRA Cloud の API がメールアドレスを返すかどうかは、ユーザーのプロフィールの公開範囲の設定で決まります。返さないとき（`emailAddress` が空）は Gravatar を確かめず、2. のダウンロードに進みます。
- この変更より前に保存した JSON には `emailAddress` が含まれています。必要なら `issue`・`search` で取り直してください。

## 出力形式

課題は以下のディレクトリ構造で出力されます：

```
output/
├── markdown/
│   ├── PROJECT1/
│   │   ├── KEY-1.md
│   │   ├── KEY-2.md
│   │   └── _index.md
│   └── PROJECT2/
│       └── KEY-10.md
├── attachments/
│   ├── KEY-1_file.pdf
│   └── KEY-2_screenshot.png
└── json/                    # json_dir が設定されている場合
    └── PROJECT1/
        ├── KEY-1.json
        └── KEY-2.json
```

## Front Matter

各課題のMarkdownファイルには、Hugo形式のFront Matter（TOML）が含まれます。

### 基本フィールド
- `title`: 課題のサマリー
- `date`: 作成日時（ISO8601形式）
- `lastmod`: 更新日時（ISO8601形式）
- `project`: プロジェクトキー
- `issue_key`: 課題キー
- `type`: ページタイプ（常に "page"）
- `issue_type`: 課題タイプ（タスク、バグ、エピック等）

### ステータス・担当者フィールド
- `status`: ステータス名（未着手、進行中、完了等）
- `assignee`: 担当者の表示名（未割り当ての場合は "未設定"）

### 日付フィールド
- `startdate`: 開始日（YYYY-MM-DD形式、設定されている場合のみ）
- `duedate`: 期限（YYYY-MM-DD形式、設定されている場合のみ）

### 階層フィールド
- `parent`: 親課題キー（サブタスクの場合のみ）
- `parent_issue_type`: 親課題タイプ（サブタスクの場合のみ）
- `rank`: 優先順位（Scrum/Kanban等で使用、設定されている場合のみ）

### タグ
- `tags`: ラベル配列（Hugo taxonomy対応）

**出力例**:

```toml
+++
title = "ユーザー登録機能の実装"
date = 2025-01-15T10:00:00+09:00
lastmod = 2025-01-18T14:30:00+09:00
project = "PROJ"
issue_key = "PROJ-123"
type = "page"
issue_type = "タスク"
status = "進行中"
assignee = "山田太郎"
startdate = "2025-01-15"
duedate = "2025-01-20"
tags = ["機能追加", "優先度高"]
+++
```

これらのフィールドにより、Hugo等の静的サイトジェネレーターでのフィルタリングやソート機能が向上します。

## テスト

```bash
go test ./...
```

テストカバレッジを確認：

```bash
go test -cover ./...
```

## 開発

### ビルドとテスト

```bash
make build
make test
make coverage
```

### デバッグログの有効化

```bash
export MIGRATE_JIRA_DEBUG=1
./migJira ...
```

## 技術仕様

### API統合
- **Jira REST API v3**: 課題情報の取得
- **Dev-Status API**（非公式）: GitHub/Bitbucket統合情報の取得

### 対応するカスタムフィールド
- テキストフィールド
- 数値フィールド
- 選択フィールド
- ユーザーピッカー
- 日付フィールド
- プルリクエスト統合フィールド

## ライセンス

MIT License