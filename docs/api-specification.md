# 個人ブログシステム API 仕様書

本ドキュメントは connect-go の HTTP/JSON 互換モードを前提とし、Protocol Buffers 定義に基づく API の仕様を記述する。

---

## Proto 定義

リポジトリの `proto/blog/v1/` に以下のファイルがある。

- `post.proto` — 記事 (PostService)
- `tag.proto` — タグ (TagService)
- `auth.proto` — 認証 (AuthService)
- `ai.proto` — AI 要約・下書き支援・校正 (AIService)

### post.proto（抜粋・要約）

```proto
syntax = "proto3";
package blog.v1;

message Post {
  string id = 1;
  string title = 2;
  string slug = 3;
  string body_markdown = 4;
  string summary = 5;
  repeated string tag_ids = 6;
  enum Status { STATUS_UNSPECIFIED = 0; DRAFT = 1; PUBLISHED = 2; }
  Status status = 7;
  string created_at = 8;
  string updated_at = 9;
  string published_at = 10;
  string thumbnail_url = 11; // サムネイル画像 URL（任意）
}

service PostService {
  rpc ListPosts(ListPostsRequest) returns (ListPostsResponse) {}
  rpc GetPost(GetPostRequest) returns (GetPostResponse) {}
  rpc CreatePost(CreatePostRequest) returns (CreatePostResponse) {}
  rpc UpdatePost(UpdatePostRequest) returns (UpdatePostResponse) {}
  rpc DeletePost(DeletePostRequest) returns (DeletePostResponse) {}
  rpc SearchPosts(SearchPostsRequest) returns (SearchPostsResponse) {}
  rpc PublishPost(PublishPostRequest) returns (PublishPostResponse) {}
}
```

リクエストとレスポンスの定義は [post.proto](../proto/blog/v1/post.proto) を参照。

---

## 各 RPC メソッド

### PostService

#### ListPosts

記事一覧を更新日時の降順で返す。同じ日時の記事は ID の降順。公開記事と管理用の下書きは別々に取得する。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | page | int32 | 任意 | 1 始まりのページ番号。省略時は 1 |
| リクエスト | page_size | int32 | 任意 | 1 ページあたり件数。省略時 20、最大 100 |
| リクエスト | status | string | 任意 | `"draft"` は管理者の下書き。空、`"published"`、その他の値は公開記事 |
| リクエスト | tag_id | string | 任意 | 指定したタグを持つ記事に絞る |
| リクエスト | omit_body | bool | 任意 | true で本文を省略。既定は false |
| レスポンス | posts | Post[] | 必須 | 記事の配列 |
| レスポンス | total_count | int32 | 必須 | 条件に一致する総件数 |

#### ListPosts — エラーコード

| Code | 条件 |
| --- | --- |
| CodePermissionDenied | 管理者の認証情報を提示せずに `draft` を指定した |

#### ListPosts — リクエスト例（JSON）

```json
{
  "page": 1,
  "pageSize": 20,
  "status": "published"
}
```

#### ListPosts — レスポンス例（JSON）

```json
{
  "posts": [
    {
      "id": "post-01",
      "title": "サンプル記事",
      "slug": "sample-post",
      "bodyMarkdown": "# 本文",
      "summary": "要約文",
      "tagIds": ["tag-1"],
      "status": "PUBLISHED",
      "createdAt": "2025-03-01T00:00:00Z",
      "updatedAt": "2025-03-01T00:00:00Z",
      "publishedAt": "2025-03-01T00:00:00Z"
    }
  ],
  "totalCount": 1
}
```

---

#### GetPost

- **概要**: 記事 ID または slug で 1 件取得。未認証の場合は公開記事のみ。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | id | string | 必須 | 記事 ID または slug |
| レスポンス | post | Post | 必須 | 記事 |

#### GetPost — エラーコード

| Code | 条件 |
| --- | --- |
| CodeInvalidArgument | id が空 |
| CodeNotFound | 指定した ID または slug の記事が存在しない |
| CodePermissionDenied | 下書きの取得に必要な管理者認証がない |

#### GetPost — リクエスト例（JSON）

```json
{
  "id": "sample-post"
}
```

#### GetPost — レスポンス例（JSON）

```json
{
  "post": {
    "id": "post-01",
    "title": "サンプル記事",
    "slug": "sample-post",
    "bodyMarkdown": "# 本文",
    "summary": "要約",
    "tagIds": ["tag-1"],
    "status": "PUBLISHED",
    "createdAt": "2025-03-01T00:00:00Z",
    "updatedAt": "2025-03-01T00:00:00Z",
    "publishedAt": "2025-03-01T00:00:00Z"
  }
}
```

---

#### CreatePost

- **概要**: 記事を新規作成。管理者認証必須。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | title | string | 必須 | タイトル |
| リクエスト | slug | string | 任意 | URL 用スラグ。省略時は title から生成。日本語（漢字/ひらがな/カタカナ）が含まれる場合は、選択中の AI プロバイダで英語スラグ化を試み、失敗または利用不可時は unidecode ベースの Slugify にフォールバックして正規化 |
| リクエスト | body_markdown | string | 任意 | 本文（Markdown）。空文字または省略で空の下書きを作成。最大 10 万文字 |
| リクエスト | summary | string | 任意 | 要約 |
| リクエスト | tag_ids | string[] | 任意 | タグ ID の配列 |
| リクエスト | thumbnail_url | string | 任意 | サムネイル画像の URL（http/https、最大 1024 文字） |
| レスポンス | post | Post | 必須 | 作成された記事（DRAFT） |

#### CreatePost — エラーコード

入力エラーは `CodeInvalidArgument`、記事スラグ重複は `CodeAlreadyExists`、管理者認証の失敗は `CodePermissionDenied` を返す。タイトルは前後の空白を除いて 1〜120 文字、要約は最大 300 文字。タグは存在する ID を重複なく最大 50 件指定できる。記事とタグの関連は同時に保存する。

---

#### UpdatePost

- **概要**: 既存記事を更新。管理者認証必須。指定したフィールドのみ更新。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | id | string | 必須 | 記事 ID |
| リクエスト | title | string | 任意 | タイトル |
| リクエスト | slug | string | 任意 | スラグ |
| リクエスト | body_markdown | string | 任意 | 省略すると既存の本文を保持。空文字を指定すると本文を消去 |
| リクエスト | summary | string | 任意 | 要約 |
| リクエスト | tag_ids | string[] | 任意 | 1 件以上指定すると全タグを置き換える |
| リクエスト | replace_tag_ids | bool | 任意 | true で空配列も置換対象とし、すべてのタグを解除できる。false で空配列・省略の場合は既存タグを保持 |
| リクエスト | expected_updated_at | string | 任意 | 編集を開始した時点の `post.updated_at`。レスポンスの値を小数秒も含めて送る |
| リクエスト | thumbnail_url | string | 任意 | サムネイル画像の URL（http/https、最大 1024 文字） |
| レスポンス | post | Post | 必須 | 更新後の記事 |

#### UpdatePost — エラーコード

存在しない記事は `CodeNotFound`、取得後に記事が変わっていて `expected_updated_at` が現在値と一致しない場合は `CodeAborted`。競合時は記事とタグを変更しない。この値を省略したクライアントには世代照合を適用しない。日時の形式不正は `CodeInvalidArgument`。タイトル、本文、スラグ、タグの制約は CreatePost と同じ。

---

#### DeletePost

- **概要**: 記事を削除。管理者認証必須。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- |
| リクエスト | id | string | 必須 | 記事 ID |
| レスポンス | （なし） | — | — | 空レスポンス |

#### DeletePost — エラーコード

ID が空の場合は `CodeInvalidArgument`、管理者認証の失敗は `CodePermissionDenied`。存在しない ID の削除は成功する。

#### SearchPosts

タイトル、本文、要約を検索し、一致する公開記事を更新日時の降順で返す。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | query | string | 必須 | 検索クエリ |
| リクエスト | omit_body | bool | 任意 | true でレスポンスの本文を省略。本文も検索対象に含む |
| リクエスト | page | int32 | 任意 | ページ番号（1 始まり） |
| リクエスト | page_size | int32 | 任意 | 1 ページあたり件数 |
| レスポンス | posts | Post[] | 必須 | 記事配列 |
| レスポンス | total_count | int32 | 必須 | 総件数 |

#### SearchPosts — エラーコード

| Code | 条件 |
| --- | --- |
| CodeInvalidArgument | query が空、または空白だけ |

#### SearchPosts — リクエスト例（JSON）

```json
{
  "query": "Next.js",
  "page": 1,
  "pageSize": 20
}
```

---

#### PublishPost

- **概要**: 記事を公開または下書きに戻す。管理者認証必須。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | id | string | 必須 | 記事 ID |
| リクエスト | unpublish | bool | 任意 | true で下書きに戻す。省略時は公開 |
| リクエスト | expected_updated_at | string | 任意 | 公開状態を変更する前に取得した `post.updated_at`。UpdatePost と同じ世代照合に使用 |
| レスポンス | post | Post | 必須 | 更新後の記事 |

#### PublishPost — エラーコード

| Code | 条件 |
| --- | --- |
| CodePermissionDenied | 管理者認証に失敗 |
| CodeNotFound | 記事が存在しない |
| CodeInvalidArgument | id が空、または日時の形式が不正 |
| CodeAborted | 指定した更新日時と現在の記事が一致しない |

---

### メディアアップロード（POST /upload）

- **概要**: 管理者認証必須の multipart アップロード。画像・動画をストレージに保存し、公開 URL を JSON で返す。サムネイルや本文 Markdown 用の URL 取得に利用する。
- **認証**: `X-Admin-Key` ヘッダー、または `Authorization: Bearer <session_token>` のいずれか。Cloudflare Access の検証を有効にした環境ではセッショントークンだけが使える。
- **リクエスト**: `Content-Type: multipart/form-data`。フィールド名 `file` で 1 ファイルを送信。
- **許可形式**: 画像（JPEG / PNG / GIF / WebP）、動画（MP4 / WebM）。画像は最大 10MB、動画は最大 100MB。
- **レスポンス**: 成功時 `200`、JSON `{"url": "https://..."}`。失敗時は `4xx` / `5xx` で JSON `{"error": "メッセージ"}`。

---

### TagService

#### ListTags

- **概要**: タグ一覧をページングで取得。認証不要。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | page | int32 | 任意 | ページ番号 |
| リクエスト | page_size | int32 | 任意 | 件数 |
| リクエスト | slug | string | 任意 | 指定したスラグで 1 件を検索。該当する場合は総件数 1、タグ本体は最初のページに返す |
| レスポンス | tags | Tag[] | 必須 | タグ配列 |
| レスポンス | total_count | int32 | 必須 | 総件数 |

**Tag フィールド**: id (string), name (string), slug (string), created_at (string, RFC3339)

#### ListTags — エラーコード

ページ番号とページサイズは共通のページング規則で補正する。スラグに該当するタグがない場合は、空の一覧と総件数 0 を返す。

---

#### CreateTag

- **概要**: タグを新規作成。管理者認証必須。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | name | string | 必須 | 表示名 |
| リクエスト | slug | string | 任意 | 指定時は前後の空白を取り除いて保存。空なら name から生成 |
| レスポンス | tag | Tag | 必須 | 作成されたタグ |

#### CreateTag — エラーコード

名前が空、またはスラグを生成できないときは `CodeInvalidArgument`。管理者認証の失敗は `CodePermissionDenied`。同一スラグの登録は DB の一意制約により失敗し、`CodeInternal` を返す。

---

#### DeleteTag

- **概要**: タグを削除。管理者認証必須。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- |
| リクエスト | id | string | 必須 | タグ ID |
| レスポンス | （なし） | — | — | 空レスポンス |

#### DeleteTag — エラーコード

ID が空なら `CodeInvalidArgument`、管理者認証の失敗は `CodePermissionDenied`。対象が存在しない場合も空の成功レスポンスを返す。

---

### AuthService

#### Login

- **概要**: 管理者としてログインし、セッショントークンを取得する。
- **Cloudflare Access**: API に `ACCESS_TEAM_DOMAIN` と `ACCESS_AUD` を設定すると、Access が付ける `Cf-Access-Jwt-Assertion` ヘッダーの検証に通ったリクエストだけを受け付ける。管理画面は `/admin/api/blog.v1.AuthService/Login` を呼び、フロントの Worker がこのヘッダーを付けたまま API へ中継する。詳細は [Cloudflare Access による管理画面の保護](cloudflare-access.md) を参照。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | email | string | 必須 | メールアドレス |
| リクエスト | password | string | 必須 | パスワード |
| レスポンス | session_token | string | 必須 | セッション識別子 |
| レスポンス | expires_at | string | 必須 | 有効期限（RFC3339） |

#### Login — エラーコード

| Code | 条件 |
| --- | --- |
| CodePermissionDenied | Cloudflare Access の検証が有効で、Access の JWT が無いか無効（メールとパスワードは照合しない） |
| CodeUnavailable | Cloudflare Access の検証が有効で、Access の公開鍵を取得できない（メールとパスワードは照合しない） |
| CodeInvalidArgument | email / password が空 |
| CodeUnauthenticated | 認証失敗（メールまたはパスワード誤り） |

#### Login — リクエスト例（JSON）

```json
{
  "email": "admin@example.com",
  "password": "********"
}
```

#### Login — レスポンス例（JSON）

```json
{
  "sessionToken": "sess_xxxx",
  "expiresAt": "2025-03-02T00:00:00Z"
}
```

---

#### Logout

`Authorization: Bearer <session_token>` で渡したセッションを無効化する。トークンの省略、期限切れ、再度のログアウトはいずれも成功する。

**リクエスト / レスポンス**: ともに空メッセージ。

ストアでの削除に失敗した場合は `CodeInternal` を返す。

---

#### GetMe

- **概要**: 認証中の管理者情報を取得。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| レスポンス | id | string | 必須 | ユーザー ID |
| レスポンス | email | string | 必須 | メールアドレス |
| レスポンス | display_name | string | 任意 | 表示名 |

#### GetMe — エラーコード: CodeUnauthenticated

---

#### UpdateProfile

- **概要**: 認証中の管理者の表示名を更新する。メールアドレスは変更できない。
- **認証**: `Authorization: Bearer <session_token>` が必須。`X-Admin-Key` では呼べない。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | display_name | string | 必須 | 表示名。前後の空白を取り除いて 1〜100 文字（Unicode のコードポイント数） |
| レスポンス | id | string | 必須 | ユーザー ID |
| レスポンス | email | string | 必須 | メールアドレス |
| レスポンス | display_name | string | 必須 | 更新後の表示名 |

#### UpdateProfile — エラーコード

| Code | 条件 |
| --- | --- |
| CodeUnauthenticated | セッショントークンが無い、無効、または期限切れ |
| CodeInvalidArgument | 表示名が空、または 100 文字を超える |

---

#### ChangePassword

- **概要**: 認証中の管理者のパスワードを変更する。
- **認証**: 管理画面の `/admin/api/blog.v1.AuthService/ChangePassword` を経由して呼ぶ。Cloudflare Access の JWT（`Cf-Access-Jwt-Assertion`）と `Authorization: Bearer <session_token>` の両方が必要で、`X-Admin-Key` では呼べない。Access の JWT は Login と同じく、`ACCESS_TEAM_DOMAIN` と `ACCESS_AUD` を設定した環境でだけ検証する。詳細は [Cloudflare Access による管理画面の保護](cloudflare-access.md) を参照。
- **新しいパスワードの規則**: 15 文字以上（Unicode のコードポイント数）、72 バイト以下（bcrypt の制約。切り詰めずにエラーにする）。文字種の指定はない。
- **漏えい照合**: 新しいパスワードを [Pwned Passwords](https://haveibeenpwned.com/API/v3#PwnedPasswords) の range API（`api.pwnedpasswords.com`）で照合する。送るのは SHA-1 の先頭 5 文字だけで、パスワードそのものは送らない。漏えいが 1 件でも見つかれば拒否する。照合できないとき（接続できない、応答が 200 以外、5 秒以内に応答が無い）は変更せずに `CodeUnavailable` を返す。
- **成功時の挙動**: パスワードの更新、既存の全セッションの失効、新しいセッションの発行を同じトランザクションで確定する。ほかの端末のセッションは無効になる。クライアントは返されたトークンに差し替える。変更とログインが重なった場合も、旧パスワードで認証したセッションは変更後に利用できない。

処理は次の順に進み、先に失敗した段階のエラーを返す。

1. Access の JWT の検証
2. セッションからのユーザーの特定
3. 入力の空チェック
4. 新しいパスワードの規則
5. 現在のパスワードの照合
6. 漏えい照合
7. 現在のパスワードと要求元セッションが引き続き有効であることを確かめ、パスワードの更新と全セッションの入れ替えを確定する

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | current_password | string | 必須 | 現在のパスワード |
| リクエスト | new_password | string | 必須 | 新しいパスワード |
| レスポンス | session_token | string | 必須 | 新しいセッション識別子 |
| レスポンス | expires_at | string | 必須 | 有効期限（RFC3339） |

#### ChangePassword — エラーコード

| Code | 条件 |
| --- | --- |
| CodePermissionDenied | Cloudflare Access の検証が有効で、Access の JWT が無いか無効 |
| CodeUnauthenticated | セッショントークンが無い、無効、または期限切れ |
| CodeUnavailable | Access の公開鍵を取得できない、または漏えい照合ができない（どちらもパスワードは変更しない） |
| CodeInvalidArgument | 入力が空、新しいパスワードが規則に合わない、現在のパスワードが違う、または漏えいが見つかった（理由は固定の日本語文で返す） |

---

### AIService

各メソッドは管理者認証を要求する。認証情報がない場合や無効な場合は `CodePermissionDenied`。指定した AI プロバイダが利用できない場合と、Vertex AI のモデル利用権限がない場合は `CodeFailedPrecondition`。その他のモデル呼び出しエラーは、内部の詳細を含めず `CodeInternal` を返す。

#### Summarize

設定されたプロバイダで本文を要約する。プロバイダを明示せず、サーバーで AI が未設定の場合は、本文の先頭から文を抽出する。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | text | string | 任意 | 前後の空白を除いて最大 10 万 Unicode 文字。空なら要約も空 |
| リクエスト | max_sentences | int32 | 任意 | 要約の目安となる文数。1〜10 の範囲外と省略時は 3 |
| レスポンス | summary | string | 必須 | 要約文 |

#### Summarize — エラーコード

本文が上限を超えると `CodeInvalidArgument` を返す。

#### Summarize — リクエスト例（JSON）

```json
{
  "text": "長い本文テキスト...",
  "maxSentences": 3
}
```

---

#### DraftSupport

- **概要**: 現在の本文とユーザーの指示に基づき、AI が提案本文を生成。管理者認証必須。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | prompt | string | 任意 | ユーザーの指示（例: 「結論を強くして」）。前後の空白を取り除く |
| リクエスト | current_body | string | 任意 | 現在の本文 |
| レスポンス | suggested_body | string | 必須 | AI が提案する本文 |

#### DraftSupport — 入力とエラーコード

指示と本文の合計が 10 万 Unicode 文字を超えると `CodeInvalidArgument` を返す。両方とも空の場合は導入段落を提案する。プロバイダを明示せず、サーバーで AI が未設定の場合は、入力を使って下書きのひな型を返す。

#### DraftSupport — リクエスト例（JSON）

```json
{
  "prompt": "結論を強くして",
  "currentBody": "# 記事\n本文..."
}
```

---

#### Proofread

- **概要**: 指定テキストの誤字脱字・表記などの指摘を AI が返す。管理者認証必須。Vertex AI 等が未設定の場合は利用不可。

| 種別 | フィールド | 型 | 必須/任意 | 説明 |
| --- | --- | --- | --- | --- |
| リクエスト | text | string | 必須 | 前後の空白を除いて 1〜10 万 Unicode 文字 |
| レスポンス | report | string | 必須 | 指摘内容のレポート（プレーンテキスト） |

#### Proofread — エラーコード

| Code | 条件 |
| --- | --- |
| CodeInvalidArgument | text が空、または文字数の上限を超える |
| CodeFailedPrecondition | 校正に必要な AI プロバイダが未設定 |

#### Proofread — リクエスト例（JSON）

```json
{
  "text": "# タイトル\n\n本文..."
}
```

---

## 共通事項

### 認証方式

- 読者は認証なしで公開記事の一覧・詳細・検索とタグ一覧を取得できる。
- 管理用の記事・タグ・AI の RPC とアップロードには、`X-Admin-Key` または `Authorization: Bearer <session_token>` を送る。Cloudflare Access の検証を有効にした環境では `X-Admin-Key` は受け付けず、セッショントークンだけが使える。
- Login はメールとパスワードを検証し、24 時間有効なトークンを発行する。Cloudflare Access の検証を有効にした環境では、Access の JWT が無い Login をメールとパスワードの照合より前に拒否する。各 API インスタンスは同じ MySQL のセッションテーブルを参照し、トークンはハッシュで保存する。GetMe と UpdateProfile は Bearer トークンを要求する。ChangePassword は Bearer トークンに加えて、Access の検証を有効にした環境では Access の JWT も要求し、成功すると全セッションを入れ替える。Logout も Bearer トークンで対象セッションを指定する。

### エラーハンドリングの共通ルール

- connect-go の [Connect Error Codes](https://connectrpc.com/docs/go/errors/) に準拠する。
- HTTP/JSON モードでは、エラーは HTTP ステータスと JSON ボディで返す（Connect のエラー形式）。
- クライアントは `code`（文字列）と `message` を解釈し、CodeNotFound / CodeInvalidArgument / CodeUnauthenticated 等で分岐する。
- サーバーは 4xx/5xx 時に一貫したエラー形式を返し、本番では内部詳細を露出しない。

### 注意事項・制約

- **HTTP/JSON 互換**: Connect の HTTP/JSON モードを前提とする。フィールド名は JSON では camelCase（例: `tagIds`, `totalCount`）となる。
- **ページング**: `page` は 1 始まりで、1 未満は 1 に補正する。`page_size` は 1〜100 を受け付け、省略時と範囲外の値には 20 を使う。
- **リクエストサイズ**: RPC のリクエスト本文が 1 MiB を超えると、ハンドラに届く前に `ResourceExhausted` を返す。`/upload` はこの上限の対象外で、画像 10 MiB・動画 100 MiB の別の上限を持つ。
- **日時**: すべて RFC3339 文字列（例: `2025-03-01T00:00:00Z`）。
- **文字数**: AI の上限は Unicode コードポイント数で数える。結合文字や複数のコードポイントからなる絵文字は複数文字になる。
- **slug**: 記事スラグは最大 80 文字。半角英小文字・数字のまとまりをハイフンまたはアンダースコアでつなぐ。タグスラグは指定した文字列の前後の空白を取り除き、空なら名前から生成する。記事とタグはそれぞれのテーブルでスラグに一意制約を持つ。
