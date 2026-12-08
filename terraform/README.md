# Terraform: ブログ GCP インフラ（Cloud SQL / Secret Manager / Cloud Run）

[セットアップ・デプロイ やること一覧](../docs/setup-deploy-checklist.md) の **4. Cloud SQL**・**5. Secret Manager**・**6. Cloud Run** を Terraform で管理するための設定です。

## 前提

- **1〜3**（GCP プロジェクト・API 有効化・WIF・Artifact Registry）は手順書どおり手動で完了していること
- 初回 `apply` の前に、**コンテナイメージを Artifact Registry に push 済み**であること

## 使い方

### 1. 変数ファイルの準備

```bash
cp terraform.tfvars.example terraform.tfvars
# project_id、admin_api_key、cloud_run_image、media_storage とバケット等の接続情報を設定
# 任意: db_root_password（既存の migrate 用パスワードを維持。省略時はランダム生成）
```

### 2. 初回: イメージの push

**重要**: Cloud Run は **linux/amd64** のイメージのみ対応しています。M1/M2 Mac などでは `--platform linux/amd64` を付けてビルドしてください。

リポジトリルートで（Makefile 使用例）:

```bash
export GCP_PROJECT_ID=your-project-id
export REGION=asia-northeast1
make docker-api
```

または手動で:

```bash
export GCP_PROJECT_ID=your-project-id
export REGION=asia-northeast1
docker build --platform linux/amd64 -t ${REGION}-docker.pkg.dev/${GCP_PROJECT_ID}/blog-repo/blog-api:latest -f backend/Dockerfile .
gcloud auth configure-docker ${REGION}-docker.pkg.dev --quiet
docker push ${REGION}-docker.pkg.dev/${GCP_PROJECT_ID}/blog-repo/blog-api:latest
```

### 3. Cloud SQL の準備と既存環境の切り替え

API は `blog_api`、CI のマイグレーションは `migrate` を使います。`db_root_password` と同名の output は、既存環境との互換性のために名前を維持した `migrate` のパスワードです。API のパスワードは別に生成します。

既存環境では、変更を main に反映する前に Cloudflare の本番自動公開を一時停止します。新しい管理画面は、編集時の更新日時の照合や全タグ解除を新しい API に依存します。旧 UI のまま DB と API を先に更新し、以下の検証が済んでから UI を公開してください。

1. 新規環境では、`terraform/` で以下を実行してデータベースとマイグレーション用ユーザーを用意します。既存環境ではこの段階を省略します。

   ```bash
   terraform init
   terraform apply -target=google_sql_database.blog -target=google_sql_user.migrate
   ```

2. DB 管理者が `SHOW GRANTS FOR 'migrate'@'%'` で `blog` のマイグレーションに必要な権限を確認します。新規インスタンスで別の DB 管理者が必要な場合は、Cloud SQL の管理者が管理用アカウントを用意します。Terraform は `root` アカウントの認証情報を設定しません。
3. 新規環境では Cloud SQL Auth Proxy 経由で `migrate -path backend/db/migrations -database "$MIGRATION_DSN" up` をリポジトリルートから実行し、`admin_sessions` を含むスキーマを準備します。既存サービスの切り替えは次の順で進めます。
   - 現行リビジョンの `MEDIA_STORAGE` と接続設定を確認します。未設定なら先に GCS または R2 のバケット、認証、公開 URL を用意します。旧イメージと現行の起動プローブを維持して、ストレージ設定のみを先に適用してください。GCS は実行サービスアカウントの書込権限と `GCS_MEDIA_BUCKET`、R2 は `R2_ACCOUNT_ID`、アクセスキー ID、秘密鍵、`R2_BUCKET`、`R2_PUBLIC_BASE_URL` が必要です。R2 の認証情報には Secret Manager の参照を使えます。
   - 過去にローカル保存を使った環境では、記事中の URL と既存バックアップを確認し、必要なファイルを永続ストレージへ移して参照先を更新します。ストレージ設定を切り替えても既存のファイルは移動しません。
   - 新しい API を CI でデプロイします。CI は `migrate` でマイグレーションを完了した後、現行の API 用 DB 接続設定を引き継いでイメージを更新します。新しいリビジョンに全トラフィックを切り替え、`/ready` が 200 を返すことを確認します。
4. 以下の SQL を実行する前に、DB 管理者が `blog_api_dml` ロールと `blog_api` ユーザーの既存用途を確認します。新規作成する API ユーザーにはこのカスタムロールを指定します。Cloud SQL for MySQL 8 では、作成時にロールを省略すると `cloudsqlsuperuser` が付与されます。既存の同名ユーザーを再利用する場合は、利用者・認証情報の移行と Terraform への import を先に行ってください。[Cloud SQL のロール](https://cloud.google.com/sql/docs/mysql/create-manage-users#creating)

   ```sql
   CREATE ROLE IF NOT EXISTS 'blog_api_dml'@'%';
   GRANT SELECT ON blog.users TO 'blog_api_dml'@'%';
   GRANT UPDATE (display_name, password_hash) ON blog.users TO 'blog_api_dml'@'%';
   GRANT SELECT, INSERT, UPDATE, DELETE ON blog.posts TO 'blog_api_dml'@'%';
   GRANT SELECT, INSERT, DELETE ON blog.tags TO 'blog_api_dml'@'%';
   GRANT SELECT, INSERT, DELETE ON blog.post_tags TO 'blog_api_dml'@'%';
   GRANT SELECT, INSERT, DELETE ON blog.admin_sessions TO 'blog_api_dml'@'%';
   SHOW GRANTS FOR 'blog_api_dml'@'%';
   ```

   DB 名に `db_name` を指定した環境では `blog` をその名前に置き換えます。`seed` は管理者を作成する作業なので、`users` への追加権限がある保守用アカウントで実行します。

   すでに `blog_api_dml` がある既存環境（本番を含む）では、アカウント設定（表示名の保存とパスワード変更）を含む API をデプロイする前に、DB 管理者が `GRANT UPDATE (display_name, password_hash) ON blog.users TO 'blog_api_dml'@'%';` だけを実行します。実行するまでは、表示名の保存とパスワード変更が権限不足で失敗します。パスワード変更は全セッションを削除してからパスワードを更新するので、この状態で試すとパスワードは変わらないままログアウトされ、再ログインが要ります。`/ready` は DB への接続だけを見るので、この不足は検知できません。`activate_all_roles_on_login` が OFF でも、`blog_api` の既定ロール（手順 6 の `SET DEFAULT ROLE`）が設定済みなら、ロールへの GRANT は接続済みのセッションにもすぐ効くので、API の再起動は要りません。`updated_at` は `ON UPDATE CURRENT_TIMESTAMP(6)` で自動更新され、列単位の GRANT に含めなくても更新できます（どちらも MySQL 8.0.46 で確認）。反映後は `SHOW GRANTS FOR 'blog_api'@'%' USING 'blog_api_dml'@'%';` で確かめます。
5. R2 を利用中なら既存の `r2_*` 変数を使います。Terraform はアクセスキー ID と秘密鍵を Secret Manager に保存し、Cloud Run にはシークレットのバージョンを渡します。同名のシークレットを別の構成で管理している場合は、所有者を確認して取り込みます。
6. `terraform apply -target=google_sql_user.blog_api` で API ユーザーを作成します。DB 管理者が `SET DEFAULT ROLE 'blog_api_dml'@'%' TO 'blog_api'@'%';` を実行し、`SHOW GRANTS FOR 'blog_api'@'%' USING 'blog_api_dml'@'%';` で API が必要とする権限を確認します。
7. `terraform plan` で SQL インスタンスと既存ユーザーの削除・置換が含まれないことを確認し、`terraform apply` します。Cloud Run は `blog_api` の DSN と起動プローブ `/ready` を使い、コンテナ向け接続が HTTP/2（h2c）になります。旧 `DATABASE_DSN` バージョンは Secret Manager に残り、Terraform の管理から外れます。新規サービスの `cloud_run_image` にも `/ready` と h2c に対応した版を指定します。
8. Terraform による設定変更で作成された新リビジョンにトラフィックが 100% 向き、`/ready` が 200 で公開記事一覧も取得できることを確認します。次に対応する UI を Cloudflare に公開して本番自動公開を再開します。開いたままの管理画面のタブを再読み込みし、再ログインしてください。以前のインスタンス内のセッションは引き継がれません。
9. ブログ API の DSN と R2 の Secret Manager バージョンは、更新後も旧リビジョンが参照できるように残します。切り戻し期間中は、旧 DB ユーザーのパスワードと権限、旧 R2 トークンと Secret Manager の読取権限も有効に保ちます。DB パスワードを同一ユーザーのもとで更新する場合は、旧パスワードを保持できるローテーションを先に準備します。R2 から別のストレージに切り替える場合は旧リビジョンの読取権限を別途維持してください。旧リビジョン・タグ付き URL・ジョブからの利用と切り戻し期間が終了した時点で、旧バージョンを手動で無効化し、旧資格情報を失効させます。R2 シークレットを再び Terraform 管理に戻す場合は保持したシークレットを import します。

#### 本番環境への適用（2026-12-01）

本番環境には、この切り替えを 2026-12-01 に適用しました。API は `blog_api` で DB に接続し、R2 の認証情報は Secret Manager から読み、Cloud Run は h2c と `/ready` の起動プローブを使います。google プロバイダは 5.x から 8.x に上げ、Terraform は `.terraform-version` の 1.17.2 で実行しました。適用後の `terraform plan` は差分なしです。適用で分かった注意点は次のとおりです。

- Cloud Run が `DATABASE_DSN` を `latest` で参照していると、`blog_api_dsn` の新しいバージョンができた時点で、旧リビジョンの新しいインスタンスもそれを読みます。先に旧リビジョンの参照を今のバージョンに固定し、そのリビジョンを戻し先にしました。Terraform が作ったサービスでは `gcloud run services update --update-secrets` が secret の注記を読めずに失敗したので、固定はコンソールの「再デプロイ」で行いました。
- Cloud SQL の `activate_all_roles_on_login` は OFF です。手順 6 の `SET DEFAULT ROLE` を実行しないと、`blog_api` のロールの権限は効きません。`/ready` は DB への接続だけを見るので、権限の不足は検知できません。apply の前に `blog_api` 本人でアプリと同じ SQL を試し、ROLLBACK で取り消しました。
- R2 の認証情報を平文の env から Secret Manager の参照に変える plan では、全文に旧い値が平文で出ることがあります。plan はファイルに保存して画面やログに出さず、`terraform show -json` から変更されるリソースと env の名前だけを取り出して確かめました。
- `-target` を付けた plan では、古い state の属性（`data.google_project` の `skip_delete`）のせいで `terraform show -json` が失敗することがあります。plan 自体は取れているので、見出しの行で確かめます。

### 4. 接続先とシークレット

- `terraform output cloud_run_url` で API の接続先を確認できます。フロントは同一オリジンの `/api` を経由します。
- Cloud SQL Auth Proxy の接続名は `terraform output -raw cloud_sql_connection_name` で取得できます。マイグレーション用の GitHub Secrets は [セットアップ手順の 8.3](../docs/setup-deploy-checklist.md#83-デプロイ時のマイグレーションci-で実行) を参照してください。

### 管理 API キーだけをローテーションする場合

`access_team_domain` と `access_aud` を指定して Cloudflare Access の検証を有効にした環境では、API は `ADMIN_API_KEY` を無視します。以下の手順は検証が無効な環境でだけ使います。

`ADMIN_API_KEY` は Secret Manager の `latest` を環境変数として参照します。新しいバージョンを有効にしても、すでに起動しているインスタンスの値は変わりません。既存の手動ローテーションを使う場合も、新しいキーを登録した後に同じイメージで新しいリビジョンを作成します。たとえば `gcloud run services update` の `--update-env-vars=ADMIN_API_KEY_VERSION=<新しいバージョン番号>` により、秘密値をコマンドに含めずリビジョンを発行できます。全トラフィックを新しいリビジョンに向け、旧リビジョンに直接届くタグ付き URL がないことも確認します。新キーが通り、旧キーが拒否されたことを確認してから、旧バージョンを無効化します。運用で使った一時的な環境変数を Terraform から取り除く場合も、新リビジョンと配信先を確認してください。[Cloud Run のシークレット読み込み](https://cloud.google.com/run/docs/configuring/services/secrets)

## リソース一覧

| リソース | 説明 |
| --- | --- |
| Cloud SQL (MySQL 8.0) | インスタンス `blog-mysql` + データベース `blog` |
| Secret Manager | `DATABASE_DSN`（Unix ソケット用 DSN）、`ADMIN_API_KEY`、R2 利用時のアクセスキー ID と秘密鍵 |
| Cloud Run v2 | サービス名は `cloud_run_service_name`（既定 `blog-backend`）。シークレット・Cloud SQL 接続・メディアストレージ用 env 付き。`access_team_domain` と `access_aud` を指定すると、管理画面のログインに Cloudflare Access の JWT を求める（[手順](../docs/cloudflare-access.md)） |
| GCS IAM（オプション） | `media_storage=gcs` かつ `gcs_media_bucket` 設定時、当該バケットに Cloud Run 実行 SA の `objectCreator` を付与 |

メディアストレージ（`media_storage`）を `gcs` または `r2` にすると、アップロード先が永続ストレージになり、Cloud Run 再起動後も画像が消えません。手順は [setup-deploy-checklist.md](../docs/setup-deploy-checklist.md) の「6.6 メディアアップロードを GCS または R2 で永続化する」を参照してください。

## 注意

- リポジトリの `.gitignore` は `terraform/terraform.tfvars` を除外しています。
- Terraform state には DB パスワード、DSN、API キー、構成した R2 認証情報が保存されます。state とバックアップの読み取り権限を絞り、暗号化した場所に保管してください。
- `cloud_run_image` は新規サービスの初回イメージです。既存サービスのイメージ更新は CI が担当します。
