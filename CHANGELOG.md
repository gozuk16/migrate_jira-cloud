# CHANGELOG

このファイルには、プロジェクトの主要な変更履歴を記録します。

## [未リリース]

### 変更
- コメントのアバターを、Atlassian の URL を直接参照する方式から、次の順で決める方式に変更
  1. メールアドレスを取得でき、Gravatar に画像があれば（`d=404` で確認）Gravatar の URL を表示する（ダウンロードしない）
  2. なければ JIRA のアバター画像を `static_dir/avatars/` にダウンロードしてサイトに置く
  3. ダウンロードできなければ `icon` を書かず、テーマが名前の頭文字を丸に入れて表示する (hugo-theme-issues)
  - 結果は accountId ごとに `avatar_cache.json` に保存する（メールアドレスは保存しない）。`convert` はキャッシュを使う
- テーマ（hugo-theme-issues サブモジュール）を更新

### セキュリティ
- `json_dir` に保存する JSON から `emailAddress` を取り除くよう変更（あわせて、JSON のキーは構造体の順ではなくアルファベット順で出力される）
- アバターのダウンロードでは、認証情報を JIRA サイト自身への https の要求にだけ付け、リダイレクト先が別のホストや http なら外す
- JQL 検索のリクエストログ（INFO）に `Authorization` ヘッダー（Basic 認証の API トークン）がそのまま出ていたのを伏せるよう修正

### 新機能
- トップページのプロジェクト一覧をプロジェクト名の昇順に表示するよう変更 (hugo-theme-issues)
- 左右サイドバーの開閉・リサイズ・Cookie保存 (hugo-theme-issues)
  - トグルボタン（◀/▶）でサイドバーを開閉
  - ドラッグハンドルでサイドバー幅を150px〜500pxの範囲で変更
  - 状態（開閉・幅）をCookieに保存し、ページ遷移後も復元
  - モバイル(768px以下)ではトグル・リサイズを非表示

### バグ修正
- テーブルセル内の `{color}` タグが変換されないバグを修正
  - テーブルセル内の `{color:#XXXXXX}テキスト{color}` が `<span style="color:...">` に変換されるよう対応
  - ヘッダーセル・データセルの両方に `convertColorMarkup` / `convertStatusLabelMarkup` を適用
- リスト要素でインデントされた空の要素がMarkdownに変換されないバグを修正
  - `** ` など空のインデントリスト項目が生のJIRAマークアップのまま出力される問題を解消
  - `convertJIRAListsToMarkdown`, `protectListLines`, `convertCellListsToHTML`, `convertQuoteListsToMarkdown` の正規表現を修正

### 新機能
- `convert`コマンドの並行実行対応
  - `--workers`（`-w`）フラグで並行数を指定可能（デフォルト: config.tomlの`convert.workers`、未設定時は4）
  - `config.toml`に`[convert]`セクション追加（`workers`設定）
  - `sync.WaitGroup`+セマフォパターンによる並行実行制御
- `issue`/`search`コマンドでConfluenceスペース名をJSONに事前保存
  - `IssueData`に`confluenceSpaces`フィールドを追加（pageID → spaceName のマップ）
  - `convert`コマンドはConfluence APIにアクセスせず、JSON内のスペース名を使用（完全オフライン化）
- 添付Markdownファイルのフロントマター`tags`からバッククオートを自動除去
  - 例: `` tags: [`test`, markdown] `` → `tags: [test, markdown]`
  - ダウンロード後に自動処理（`sanitizeMarkdownFrontMatter()`）
- `renderedFields.description` を廃止し、常に `fields.description`（Jira Wikiマークアップ）を使用
  - `<ul><li>` などのHTMLタグが本文に混入する問題を解消
- プロジェクトキーキャッシュ機能を追加（`project_keys.json`）
  - `issue`/`search` コマンド実行時にJira APIからプロジェクトキー一覧を取得・保存
  - `convert` コマンドではキャッシュファイルがあれば読み込んで使用
- プレーンテキストの課題キー（`SCRUM-1` 等）をMarkdownリンクに自動変換
  - プロジェクトキー一覧と照合し、同プロジェクトは `[SCRUM-1](../scrum-1/)`、別プロジェクトは `[OTHER-1](../../other/other-1/)` に変換
- Jira旧仕様の `[URL]` リンク記法をMarkdownリンクに変換
  - `[https://example.com]` → `[https://example.com](https://example.com)`

### リファクタリング
- 日付処理のリファクタリング
  - 日付フォーマット文字列を定数化（`dateFormatDateTime`, `dateFormatDate`, `jiraTimeLayout`）
  - `formatCommentDate` を削除し `formatTimeString` に統合（同一ロジックの重複解消）
  - `formatRFC3339` 関数を追加（開発情報セクションのインラインパース処理を共通化）
  - `formatTime` に `.Local()` を追加してシステムタイムゾーンに変換
  - 日付フォーマットを `2006-01-02 15:04:05` に統一

### 新機能
- 日付フォーマットの統一とタイムゾーン対応
  - すべての日付表示を `2006-01-02 15:04:05` 形式に統一（期限・Front Matterを除く）
  - システムタイムゾーンに変換して表示（`.Local()`）
  - コメント日付のフォールバック処理を削除
  - 変更履歴の日付パースをJIRA形式に統一
- PRの更新日時を取得・表示
  - GraphQLクエリに `lastUpdate` を追加
  - `DevPullRequest` に `LastUpdate` フィールドを追加
  - Markdown出力のPR行にステータスと並べて更新日時を表示
- 開発情報（ブランチ/コミット/PR）にリポジトリ名を追加
  - `DevBranch`, `DevRepoCommit`, `DevPullRequest` に `RepositoryName` フィールドを追加
  - GraphQLレスポンスのリポジトリ情報を変換時に保持
  - Markdown出力をリポジトリ毎にグルーピングして表示
- PRのマージ先ブランチ名を取得・表示
  - GraphQLクエリの `repository.pullRequests` に `destinationBranchName` を追加
  - `DevPullRequest` に `Destination` フィールドを追加
  - Markdown出力のPR情報に「マージ先」行を追加
- 非画像添付ファイル参照 `[^filename.ext]` のMarkdown変換に対応
  - `[^file.xlsx]` → `[file.xlsx](file.xlsx)` の基本形式
  - `[表示テキスト|^file.pdf]` → `[表示テキスト](file.pdf)` のテキスト指定形式
  - 説明文とコメントの両方で変換を実行
- DevDetailsDialog GraphQLクエリでコミット情報を取得・表示
  - GraphQLクエリに `commits` フィールドを追加（コミットID、メッセージ、作成者、日時、URL）
  - Markdown出力の開発情報セクションにコミットサブセクションを追加（ブランチとPRの間に表示）
  - `DevStatusDetailItem` に `Commits` フィールド、`DevRepoCommit` 構造体を追加
- DevDetailsDialog/Dev-Status APIの生レスポンスJSONをIssueDataに保存
  - `IssueData` に `DevStatusRawJSON` フィールド（`json.RawMessage`）を追加
  - GraphQL API (`DevDetailsDialog`) / REST API (`dev-status`) の生レスポンスをそのまま保持
  - 変換時に失われる情報（リポジトリ名、InstanceType情報等）も保存される
  - convertコマンドでJSONファイル読み込み時に自動的に復元
  - 既存のJSONファイル（フィールドなし）との後方互換性あり
- 出力形式をHugo Leaf Bundle形式に変更
  - `PROJECT/ISSUE-KEY.md` → `PROJECT/ISSUE-KEY/index.md`
  - 添付ファイル（画像等）をMarkdownファイルと同じディレクトリに配置
  - 画像パスを単純な相対パス（`image.png`）に変更
  - `attachments_dir` 設定はconvertコマンドの移行用にオプションとして残存
  - convertコマンドで旧attachmentsディレクトリからの自動コピーに対応
- JIRA インスタンス内の課題へのリンクを相対パスリンク形式に自動変換
  - 説明文、コメント、カスタムフィールド内のJIRA URLが対象
  - config.tomlで設定されたJIRAインスタンスのURLと一致するリンクのみ変換
  - 例: `[https://example.atlassian.net/browse/PROJ-1|smart-link]` → `[PROJ-1](../PROJ-1/)`

### 修正
- ベアURL（裸のURL）内のアンダースコアが `\_` にエスケープされてautolinkで壊れる問題を修正
  - `escapeRemainingUnderscores` でベアURLを保護してから `_` エスケープを実行するよう変更
  - 例: `https://example.com/path_1_23/` が `https://example.com/path\_1\_23/` になる問題を解消

### 新機能
- 添付ファイル名のUnicode正規化（NFC）対応
  - ダウンロード時に `norm.NFC.String()` でファイル名をNFCに正規化
  - macOSのHFS+/APFSがNFD形式（濁点・半濁点を分離）に変換する問題を防止
  - LinuxホストにアップロードしてもMarkdown内のリンクと一致するよう保証
  - `golang.org/x/text/unicode/norm` パッケージを使用
- JIRAのボールド+イタリック組み合わせ記法（`*_text_*`）を `***text***` に変換
  - `convertBoldMarkup` 後に `**_..._**` → `***...***` の変換ステップを追加
- JIRA下線記法（`+text+`）を `<u>text</u>` に変換
  - 上付き（`^text^`）・下付き（`~text~`）と同パターンで実装
- JIRAの混在リスト記法（`#*`, `*#`, `#**` など）のMarkdown変換に対応
  - `#*` = 連番の子として箇条書き → `    - `
  - `*#` = 箇条書きの子として連番 → `    1. `
  - プレフィックスの最後の文字で種別を判定（`*` → `-`、`#` → `1.`）

### 修正
- UNCパス（`\\server\share\...`）のバックスラッシュがMarkdownレンダリングで消える問題を修正
  - コードブロック・インラインコード保護後に `\` → `\\` のエスケープを追加
  - インラインコード・コードブロック内は影響なし（プレースホルダーで保護済み）
- パンくずリスト・サブタスク・子作業項目・関連リンクのIssueリンクURLが大文字のままで本番環境で404になる問題を修正
  - `generateTitle`, `generateSubtasks`, `generateChildIssues`, `generateIssueLinks` の計6箇所で `strings.ToLower()` を適用
- JIRAのコードブロック（`{code}`/`{noformat}`）内にMarkdownのコードブロック記法（` ``` `）が含まれる場合、変換後にコードブロックが意図しない位置で閉じられる問題を修正
  - CommonMarkの仕様に従い、外側フェンスのバッククオート数を内側の最長連続バッククオートより1つ多くする `fenceForContent` 関数を追加
  - `{code:lang}`, `{code}`, `{noformat}` の3パターン全てに対応
- `FOO_BAR_` のような末尾/先頭が非英数字なスネークケースがイタリック記法（`*...*`）に誤変換される問題を修正
  - `convertItalicMarkup` のスネークケース判定を「前後**両方**英数字」から「前後**どちらか**英数字」に変更（`&&` → `||`）
- JIRAの見出し（h2.～h6.）がMarkdown変換後にプレースホルダーとして残る問題を修正
  - `protectListLines()`関数がMarkdownの見出し（##、###など）をリストとして誤検出していた
  - 見出しパターンを追加して保護対象から除外
  - プレースホルダーのインデックス不一致を修正
- 古いJIRAのリスト形式（先頭にスペースが入る` * `や` # `）に対応
- カスタムフィールド内の開発情報（repository情報）が基本情報セクションに表示される問題を修正
  - `repository=`を含む文字列も開発フィールドとして認識するように改善
  - より汎用的な`dataType=`と`count=`のパターンも追加

### 改善
- 開発情報セクションの表示順序をJIRA仕様に合わせた
  - ブランチ → プルリクエストの順序で出力（従来はプルリクエスト → ブランチ）
  - JIRAのUI表示順序と一致するように修正
- ブランチの最終コミット情報をMarkdownに出力
  - GraphQL APIで取得した`lastCommit`情報（コミットハッシュ、タイムスタンプ）を表示
  - ブランチセクション内にコミット情報を追加表示
  - 表示形式: `- 最終コミット: [`abc1234`](url) (2025-01-15 14:30:05)`
- 開発情報取得（Dev-Status API）の詳細なデバッグログを追加
  - `LOG_LEVEL=DEBUG` 環境変数を設定することで `debug.log` に詳細なログを出力
  - リクエスト詳細（URL、パラメータ）、レスポンス詳細（ステータスコード、ボディ、実行時間）、エラー詳細を記録
  - 開発情報が取得できないケースの原因調査に活用
- テーブル内のJIRAリスト要素をHTMLリストに変換
  - `*` で始まる箇条書きは `<ul><li>` に変換
  - `#` で始まる番号付きリストは `<ol><li>` に変換
  - ネストされたリストにも対応
  - Markdownレンダラーでリストとして正しく表示される

### 変更
- RankフィールドのカスタムフィールドIDを設定可能に
  - `config.toml`の`[display]`セクションで`rank_field_id`を設定可能
  - デフォルト値: `customfield_10019`
  - JIRAインスタンスによってRankのフィールドIDが異なる場合に対応
- Start dateフィールドのカスタムフィールドIDを設定可能に
  - `config.toml`の`[display]`セクションで`start_date_field_id`を設定可能
  - デフォルト値: `customfield_10015`
  - JIRAインスタンスによってStart dateのフィールドIDが異なる場合に対応

- コメントの出力形式を改善
  - 昇順（古い順）で出力
  - タイトルを「投稿者名 投稿日」形式に変更（`###`見出しから`---`区切りに変更）
  - 投稿日を `yyyy-mm-dd hh:mm` 形式に変更
  - 返信コメントに ↩️ マークを付与

### 追加
- Confluenceリンク取得機能を追加
  - JIRA課題に紐づくConfluenceページリンクを自動取得
  - Markdown出力に「Confluenceコンテンツ」セクションを追加
  - RemoteLink API（`/rest/api/2/issue/{issueKey}/remotelink`）を使用

- GraphQL APIによる開発情報取得をサポート
  - `config.toml`の`[development]`セクションで`api_type`を設定可能（"rest" or "graphql"）
  - GraphQL API（`/jsw2/graphql`）を使用することで、複数のプロバイダーの情報を1回のリクエストで取得可能
  - REST API（`/rest/dev-status/1.0/issue/detail`）との選択が可能（デフォルト: "rest"）
  - GraphQL APIではより詳細な情報（PR の確認者情報、削除済み PR など）も取得可能

- 削除済みユーザーの名前マッピング機能を追加
  - `config.toml`の`[deletedUsers]`セクションで`accountId`と表示名のマッピングを設定可能
  - `accountType`が`"unknown"`（退職等でアカウント削除済み）の場合に設定した名前を表示
  - 設定例: `"557058:xxx-xxx" = "山田 太郎"`

- Σ（集計）時間フィールドの表示機能を追加
  - `aggregatetimeoriginalestimate` → Σ初期見積り
  - `aggregatetimeestimate` → Σ残り時間
  - `aggregatetimespent` → Σ作業時間
  - サブタスクを含む合計時間を表示（JIRAのUIに合わせてΣ記号を使用）

- searchコマンドで`_index.md`を生成するように改善
  - 検索結果に含まれる各プロジェクトに対して`_index.md`を自動生成
  - 複数プロジェクトの課題が含まれる場合も重複なく生成

- カスタムステータスラベルの変換機能を追加
  - JIRAの `{color:#FF991F}*[ テキスト ]*{color}` パターンをカスタムステータスラベルとして変換
  - 出力形式: `<span class="status-label status-label-warning">テキスト</span>`
  - 通常の文字色変更 `{color:#XXX}テキスト{color}` とは別処理
  - 対応色マッピング:
    - `#ff991f` → `status-label-warning`（オレンジ/警告）
    - `#00b8d9` → `status-label-teal`（ティール/OK）
    - `#36b37e` → `status-label-success`（緑/成功）
    - `#ff5630` → `status-label-danger`（赤/危険）
    - `#6554c0` → `status-label-purple`（紫）
    - `#97a0af` → `status-label-gray`（グレー）
  - 未知の色は `<span class="status-label">テキスト</span>` として出力
  - CSS参考（Hugoテーマ用）:
    ```css
    .status-label { display: inline-block; padding: 2px 8px; border-radius: 3px; font-size: 0.85em; font-weight: bold; }
    .status-label-warning { background: #fff3cd; color: #856404; }
    .status-label-teal { background: #d1ecf1; color: #0c5460; }
    .status-label-success { background: #d4edda; color: #155724; }
    .status-label-danger { background: #f8d7da; color: #721c24; }
    .status-label-purple { background: #e2d9f3; color: #4a2c7a; }
    .status-label-gray { background: #e9ecef; color: #495057; }
    ```

- {color}マクロの変換機能を追加
  - JIRAの `{color:#XXX}テキスト{color}` をインラインスタイルで変換
  - 出力形式: `<span style="color:#XXX">テキスト</span>`
  - JIRAで指定されたカラーコードをそのまま使用するため、JIRAと完全に一致した色で表示
  - JIRAのカラーパレット（21色）および色名指定（red等）に対応

- ステータスマクロ変換機能を追加
  - JIRAの `{status:colour=Green}テキスト{status}` マクロをHTMLスパンに変換
  - 出力形式: `<span class="status status-green">テキスト</span>`
  - 対応色: Green, Yellow, Red, Blue, Blue-gray, Grey, Gray
  - `colour` と `color` の両方の綴りに対応
  - 色なしの場合は `<span class="status">テキスト</span>` として出力
  - CSS参考（Hugoテーマ用）:
    ```css
    .status { display: inline-block; padding: 2px 8px; border-radius: 3px; font-weight: bold; }
    .status-green { background: #dff0d8; color: #3c763d; }
    .status-yellow { background: #fcf8e3; color: #8a6d3b; }
    .status-red { background: #f2dede; color: #a94442; }
    .status-blue { background: #d9edf7; color: #31708f; }
    .status-gray { background: #f5f5f5; color: #777; }
    ```

- JSON保存機能とオフライン変換コマンドを追加
  - `json_dir` 設定: APIレスポンスをJSONファイルとして保存
  - `convert` コマンド: JSONファイルからMarkdownを生成（APIアクセス不要）
  - `jsonsaver.go`: JSON保存・読み込み機能の実装
    - `IssueData` 構造体: 課題データ、開発情報、親子課題情報を包含
    - `JSONSaver` 構造体: 保存・読み込みメソッドを提供
  - ユースケース: Markdown出力フォーマット変更後の再変換、バッチ処理、バックアップ

- ユーザーメンション変換機能を追加
  - JIRAのメンション形式 `[~accountid:xxx]` をMarkdown形式 `<span class="mention">@username</span>` に変換
  - HTMLの `<span>` タグに `class="mention"` を付与してCSSでスタイル可能に対応
  - `UserMapping` 型を追加し、アカウントIDから表示名へのマッピングを実装
  - `customfields.go`: `BuildUserMappingFromIssue` 関数を追加
  - Reporter、Assignee、Comment作成者、変更履歴の作成者を自動的にマッピング

- 期限フィールドを追加
  - 課題の期限（Duedate）をMarkdown出力に追加
  - 期限が設定されている場合のみ "YYYY-MM-DD" 形式で表示

- 時間管理フィールドを追加
  - 初期見積り（Original Estimate）
  - 残り時間（Remaining Estimate）
  - 作業時間（Time Spent）
  - 各フィールドは値が設定されている場合のみ表示

- ラベルと親課題フィールドを追加
  - ラベル（Labels）: 課題に設定されているラベルをカンマ区切りで表示
  - 親課題（Parent）: サブタスクの親課題キーを表示
  - 各フィールドは値が設定されている場合のみ表示

- サブタスクと関連リンクセクションを追加
  - サブタスク（Subtasks）: 課題のサブタスクを独立したセクションとして表示
    - 各サブタスク: キー、タイトル、ステータスを表示
  - 関連リンク（Issue Links）: 課題の関連リンクを独立したセクションとして表示
    - Outward/Inward両方の関連を表示
    - 各リンク: リンクタイプ、関連課題キー、タイトル、ステータスを表示

- 課題キーのMarkdownリンク化
  - サブタスク、関連リンク、親課題の課題キーをクリック可能なMarkdownリンクに変換
  - リンク形式: `[KEY](../KEY/)` （ディレクトリベースURL）
  - Hugoなどの静的サイトジェネレーターでのディレクトリ構造に対応
  - 各課題は `output/markdown/{PROJECT}/{ISSUE-KEY}/index.md` として出力される想定

- 開発統合フィールドの表示改善
  - Bitbucket Cloud、GitHub等のプルリクエスト統合フィールドを人間が読める形式で表示
  - `isDevelopmentField` 関数を追加: 開発フィールドを検出
  - `formatDevelopmentField` 関数を追加: プルリクエスト数と状態を抽出
  - 表示形式: "Pull Request: N open/merged/closed"
  - 情報が抽出できない複雑なフィールドは非表示

- 開発情報の詳細取得機能（Dev-Status API統合）
  - JIRA Dev-Status API（非公式）を使用してブランチ名、PR名、PR作成者などの詳細情報を取得
  - 新しい「開発情報」セクションをMarkdown出力に追加
    - プルリクエスト: PR名、作成者、ブランチ名、状態、URLを表示
    - ブランチ: ブランチ名とURLを表示
  - 設定ファイル（config.toml）に開発情報詳細取得の有効/無効設定を追加
    - `[development]` セクション: `enabled` (デフォルト: false)、`application_type` ("github", "bitbucket", "stash")
  - `jiraclient.go`: Dev-Status API用の構造体とメソッドを追加
    - `DevStatusDetail`, `DevStatusDetailItem`, `DevBranch`, `DevPullRequest`, `DevPullRequestBranch`, `DevAuthor`
    - `GetDevStatusDetails()` メソッド: Dev-Status APIから開発情報の詳細を取得
  - `customfields.go`: 開発フィールドの詳細表示機能を追加
    - `FormatDevelopmentFieldWithDetails()` 関数: Dev-Status詳細情報を含むフォーマット
    - `extractDevelopmentSummary()` ヘルパー関数: サマリー情報を抽出
  - `mdwriter.go`: Markdown出力の拡張
    - `WriteIssue()` と `generateMarkdown()` のシグネチャに `devStatus` パラメータを追加
    - 開発情報セクション（## 開発情報）を追加
    - カスタムフィールド表示で開発フィールドを詳細表示または非表示に変更
  - `main.go`: fetchIssueとsearchIssues関数でDev-Status API呼び出しを統合
    - config.Development.Enabledがtrueの場合のみAPI呼び出し
    - API失敗時は警告ログのみで処理継続（既存機能に影響なし）
  - 基本情報セクションから開発フィールドを非表示化
    - 詳細情報は「開発情報」セクションで表示するため、重複を避ける
  - 非公式APIのため、設定でデフォルト無効、失敗時のフォールバック処理を実装

- フロントマターに新しいフィールドを追加
  - ステータス（status）: 課題のステータス名を常に出力
  - 担当者（assignee）: 担当者の表示名を常に出力（未割り当ての場合は "未設定"）
  - 開始日（startdate）: Start dateフィールドの値（設定されている場合のみ、YYYY-MM-DD形式）
  - 期限（duedate）: 課題の期限（設定されている場合のみ、YYYY-MM-DD形式）
  - これらのフィールドにより、Hugo等の静的サイトジェネレーターでのフィルタリングやソート機能が向上

### 変更
- 時間表示形式を小数点形式に変更
  - JIRAの文字列形式（例：2h 30m）から小数点形式（例：2.50h）に変更
  - `formatTimeSeconds` メソッドを追加し、秒数を時間に変換
  - TimeTrackingの秒数フィールド（`OriginalEstimateSeconds`、`RemainingEstimateSeconds`、`TimeSpentSeconds`）を使用
  - JIRAのConfiguration API設定（1日=X時間）は既に秒数に反映されているため、秒数÷3600で正しい時間数を計算

- 開発統合フィールドの表示改善（型の問題を修正）
  - 開発フィールド（customfield_10000）がstring型として格納されていることを発見
  - `FormatCustomFieldValue` 関数のstring caseに開発フィールドのパターン検出を追加
  - 文字列中に "pullrequest=" または "\"pullrequest\"" が含まれる場合、ユーザーフレンドリーなメッセージを表示
  - 表示メッセージ: "Development field (詳細はJIRAで確認)"
  - リフレクションを使った汎用的なマップ型処理を追加（default caseでreflect.Kindを使用）
  - デバッグログの追加と削除により根本原因を特定

- 開発フィールドの表示を詳細セクションに移動
  - 基本情報セクションから開発フィールドを非表示化（空文字列を返す）
  - 「開発情報」セクションで詳細情報を表示するため、基本情報での重複表示を避ける
  - `FormatCustomFieldValue` 関数: 文字列型の開発フィールドは空文字列を返すように変更
  - `mdwriter.go`: カスタムフィールド表示で `isDevelopmentField` を使用して開発フィールドを検出
    - 開発フィールドの場合は `FormatDevelopmentFieldWithDetails` を使用
    - 値が空の場合はフィールド自体を非表示

### テスト

#### mdwriter_test.go
- `TestConvertStatusMarkup`: ステータスマクロ変換のテスト（11ケース）
  - 各色（Green, Yellow, Red, Blue, Grey, Gray, Blue-gray）、色なし、複数ステータス、大文字小文字混在
- `TestConvertJIRAMention`: ユーザーメンション変換のテスト（5ケース）
- `TestDuedateField`: 期限フィールドのテスト（2ケース）
- `TestTimeTrackingFields`: 時間管理フィールドのテスト（4ケース）
- `TestFormatTimeSeconds`: 秒数から時間への変換テスト（10ケース）
  - 0秒、1時間、30分、7時間15分、1時間30分、2時間30分、15分、2時間、8時間、10時間
- `TestLabelsAndParentFields`: ラベルと親課題フィールドのテスト（6ケース）
  - 単一ラベル、複数ラベル、ラベル無し、親課題有り、親課題無し、両方有り
- `TestSubtasksField`: サブタスクフィールドのテスト（3ケース）
  - サブタスク有り、サブタスク無し、ステータスnil
  - 期待値を `../KEY/` 形式のリンクに更新
- `TestIssueLinksField`: 関連リンクフィールドのテスト（5ケース）
  - Outward関連、Inward関連、両方有り、関連無し、Fieldsがnil
  - 期待値を `../KEY/` 形式のリンクに更新

#### customfields_test.go（新規作成）
- `TestGetSortedCustomFieldKeys`: カスタムフィールドキーのソートテスト（3ケース）
- `TestBuildFieldNameCache`: フィールド名キャッシュ構築テスト（2ケース）
- `TestGetFieldName`: フィールド名取得テスト（3ケース）
- `TestFormatCustomFieldName`: カスタムフィールド名フォーマットテスト（3ケース）
- `TestIsCustomFieldEmpty`: カスタムフィールド空判定テスト（8ケース）
- `TestFormatCustomFieldValue`: カスタムフィールド値フォーマットテスト（16ケース）
  - nil、空文字列、文字列、数値、bool、配列、オブジェクトなど
  - 開発フィールド（pullrequest）のテストケースを追加（2ケース）
- `TestBuildUserMappingFromIssue`: 課題からユーザーマッピング構築テスト（4ケース）
- `TestBuildUserMapping`: 複数課題からユーザーマッピング構築テスト（2ケース）
- `TestIsDevelopmentField`: 開発フィールド検出のテスト（5ケース）
- `TestFormatDevelopmentField`: 開発フィールド整形のテスト（5ケース）

#### テストサマリー
- テストファイル数: 2個（mdwriter_test.go、customfields_test.go）
- テストケース合計: 120個（すべてパス、109個から11個追加）
- テストカバレッジ: 46.3%（34.2%から12.1%向上）

### 技術的な詳細
- `mdwriter.go`: `convertStatusMarkup()` メソッドを追加（ステータスマクロ変換）
- `mdwriter.go`: `mapStatusColor()` ヘルパー関数を追加（JIRA色名→CSSクラス名のマッピング）
- `mdwriter.go`: `MarkdownWriter` 構造体に `userMapping` フィールドを追加
- `mdwriter.go`: `convertJIRAMarkupToMarkdown` メソッドでメンション変換を実装
- `mdwriter.go`: ラベル（`issue.Fields.Labels`）と親課題（`issue.Fields.Parent`）の表示を追加
  - 親課題もMarkdownリンク形式で表示: `[KEY](../KEY/)`
- `mdwriter.go`: サブタスク（`issue.Fields.Subtasks`）と関連リンク（`issue.Fields.IssueLinks`）の独立したセクションを追加
  - サブタスク: 各サブタスクをMarkdownリンク形式で表示（227-240行目）
    - 形式: `[KEY](../KEY/)` （課題キー → ディレクトリへのリンク）
  - 関連リンク: Outward/Inward両方の関連をMarkdownリンク形式で表示（242-274行目）
    - 形式: `[KEY](../KEY/)` （課題キー → ディレクトリへのリンク）
  - ディレクトリベースURLを使用し、Hugoなどの静的サイトジェネレーターに対応
- `customfields.go`: 開発統合フィールドの特別処理を追加
  - `isDevelopmentField` 関数: 開発フィールド（Bitbucket、GitHub等）を検出（93-99行目）
  - `formatDevelopmentField` 関数: プルリクエスト数と状態を抽出（101-147行目）
  - `FormatCustomFieldValue` 関数: 開発フィールドの特別処理を追加（196-200行目）
  - `IsCustomFieldEmpty` 関数: 開発フィールドの空判定を追加（85-91行目）
- `customfields.go`: 開発フィールドの型の問題を修正
  - `reflect` パッケージをインポートに追加（リフレクションによる型判定）
  - `FormatCustomFieldValue` 関数のstring caseに開発フィールドパターン検出を追加（166-177行目）
  - default caseにリフレクションベースのマップ処理を追加（220-250行目）
  - デバッグログを使用して開発フィールドがstring型として格納されていることを特定
- `main.go`: `fetchIssue` と `searchIssues` 関数で `UserMapping` を構築して使用
