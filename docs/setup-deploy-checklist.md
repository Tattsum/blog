# セットアップ・デプロイ やること一覧（詳細手順）

**対象**: 個人ブログを GCP Cloud Run（API）と Cloudflare Pages（フロント）で本番運用するまでの作業一覧。  
**記載基準**: 2026年3月時点の公式ドキュメントおよび推奨されるやり方に基づく。

関連: [ADR-002（ホスティング方針）](adr/002-hosting-cloudflare-and-cloudrun.md)。

---

## 全体の流れ

1. **GCP 準備** … プロジェクト・課金・API 有効化
2. **GCP 認証（CI 用）** … Workload Identity Federation（鍵レス）またはサービスアカウントキー
3. **Artifact Registry** … コンテナイメージ保存用リポジトリ
4. **Cloud SQL** … MySQL インスタンス・DB・マイグレーション（**Terraform 可**: 4〜6 を [terraform/README.md](../terraform/README.md) で一括実施可能）
5. **Secret Manager** … DSN や API キーなどのシークレット
6. **Cloud Run** … API の初回デプロイとサービス URL の確認
7. **Cloudflare Pages** … リポジトリ連携・ビルド設定・環境変数（手動）
8. **動作確認** … フロントから API への通信・管理画面ログイン

---

## 1. GCP プロジェクトの準備

### 1.1 やること

- [ ] GCP プロジェクトを作成する（または既存を利用する）
- [ ] 課金を有効にする
- [ ] 必要な API を有効にする

### 1.2 詳細手順（2026年3月時点）

1. **プロジェクト作成**
   - [Google Cloud Console](https://console.cloud.google.com/) にログイン
   - 画面上部のプロジェクト選択 → 「新しいプロジェクト」→ プロジェクト名・ID を入力（例: `myblog-prod`）
   - 作成後、プロジェクト ID を控える（以降 `GCP_PROJECT_ID` として参照）

2. **課金の有効化**
   - 「お支払い」→ 課金アカウントをリンク（未作成の場合は作成）
   - プロジェクトに課金アカウントが紐づいていることを確認

3. **必要な API の一括有効化**

   ```bash
   export GCP_PROJECT_ID=your-project-id   # 実際の ID に置き換え
   gcloud config set project $GCP_PROJECT_ID

   gcloud services enable \
     run.googleapis.com \
     sqladmin.googleapis.com \
     secretmanager.googleapis.com \
     artifactregistry.googleapis.com \
     iamcredentials.googleapis.com \
     cloudbuild.googleapis.com \
     servicenetworking.googleapis.com \
     compute.googleapis.com
   ```

   - `iamcredentials.googleapis.com`: Workload Identity Federation（OIDC）で GitHub Actions から鍵なし認証する場合に必要
   - `servicenetworking.googleapis.com` / `compute.googleapis.com`: Cloud SQL をプライベート IP で使う場合に必要（後述）

---

## 2. CI/CD 用の GCP 認証（GitHub Actions）

GitHub Actions から Cloud Run へデプロイするには、**Workload Identity Federation（OIDC）** を使う方法（鍵なし・推奨）と、**サービスアカウントキー** を GitHub Secrets に登録する方法があります。2026年時点では鍵レス（OIDC）が推奨です。

**機密情報について**: プロジェクト ID や GitHub の org/repo などは `.envrc` に設定し、リポジトリにはコミットしないことを推奨します。`.envrc` は `.gitignore` に含まれており、サンプルは `.envrc.example` を参照してください。

### 2.1 やること

- [ ] **方法 A（推奨）**: Workload Identity Federation を設定し、GitHub の OIDC で GCP に認証する
- [ ] **方法 B**: サービスアカウントキーを発行し、GitHub Secrets に登録する
- [ ] デプロイ用サービスアカウントに必要な IAM ロールを付与する

### 2.2 方法 A: Workload Identity Federation（OIDC）の詳細手順

1. **Workload Identity プールの作成**

   ```bash
   # 未設定なら .envrc.example を .envrc にコピーして値を設定し、source .envrc または direnv allow
   export GCP_PROJECT_NUMBER=$(gcloud projects describe $GCP_PROJECT_ID --format='value(projectNumber)')

   gcloud iam workload-identity-pools create $POOL_NAME \
     --project=$GCP_PROJECT_ID \
     --location=global \
     --display-name="GitHub Actions"
   ```

2. **OIDC プロバイダの追加**

   **重要**: GCP では attribute condition が必須です。条件で参照する claim は attribute-mapping に含める必要があります。

   ```bash
   # 自分の GitHub の org / リポジトリ名に合わせて変更（.envrc で export している場合は不要）
   # GITHUB_REPO はリポジトリ名のみ（例: blog）。principalSet の path が attribute.repository/ORG/REPO になる
   export GITHUB_ORG=YOUR_ORG_OR_USERNAME
   export GITHUB_REPO=blog

   gcloud iam workload-identity-pools providers create-oidc $PROVIDER_NAME \
     --project=$GCP_PROJECT_ID \
     --location=global \
     --workload-identity-pool=$POOL_NAME \
     --display-name="GitHub OIDC" \
     --attribute-mapping="google.subject=assertion.sub,attribute.actor=assertion.actor,attribute.repository=assertion.repository,attribute.repository_owner=assertion.repository_owner" \
     --attribute-condition="assertion.repository_owner=='$GITHUB_ORG'" \
     --issuer-uri="https://token.actions.githubusercontent.com"
   ```

3. **デプロイ用サービスアカウントの作成とロール付与**

   必ず先にサービスアカウントを作成してから、ロールを付与してください。

   ```bash
   export SA_NAME=blog-deploy
   export SA_EMAIL=${SA_NAME}@${GCP_PROJECT_ID}.iam.gserviceaccount.com

   # 3.1 サービスアカウントを作成（未作成の場合のみ）
   gcloud iam service-accounts create $SA_NAME \
     --project=$GCP_PROJECT_ID \
     --display-name="Blog API Deploy"

   # 3.2 ロールを付与（上記の作成後に実行）
   gcloud projects add-iam-policy-binding $GCP_PROJECT_ID \
     --member="serviceAccount:${SA_EMAIL}" \
     --role="roles/artifactregistry.writer"
   gcloud projects add-iam-policy-binding $GCP_PROJECT_ID \
     --member="serviceAccount:${SA_EMAIL}" \
     --role="roles/run.admin"
   gcloud projects add-iam-policy-binding $GCP_PROJECT_ID \
     --member="serviceAccount:${SA_EMAIL}" \
     --role="roles/iam.serviceAccountUser"
   ```

4. **GitHub リポジトリにだけ権限を渡す（プールの IAM バインド）**

   ```bash
   gcloud iam service-accounts add-iam-policy-binding $SA_EMAIL \
     --project=$GCP_PROJECT_ID \
     --role="roles/iam.workloadIdentityUser" \
     --member="principalSet://iam.googleapis.com/projects/${GCP_PROJECT_NUMBER}/locations/global/workloadIdentityPools/${POOL_NAME}/attribute.repository/${GITHUB_ORG}/${GITHUB_REPO}"
   ```

5. **GitHub Actions ワークフローでの利用**

   - リポジトリの **Settings → Secrets and variables → Actions** で **Variables** を追加:
     - `GCP_PROJECT_ID`: 上記のプロジェクト ID
     - （任意）`GCP_REGION`: 例 `asia-northeast1`
   - **Secrets には GCP の鍵を登録しない**（OIDC で認証するため）
   - ワークフロー側では `google-github-actions/auth` で `workload_identity_provider` と `service_account` を指定する（後述「ワークフロー例」参照）

### 2.3 方法 B: サービスアカウントキーを使う場合

1. 上記と同様にデプロイ用サービスアカウント `blog-deploy` を作成し、`roles/artifactregistry.writer` / `roles/run.admin` / `roles/iam.serviceAccountUser` を付与する。
2. キーを発行:

   ```bash
   gcloud iam service-accounts keys create key.json \
     --project=$GCP_PROJECT_ID \
     --iam-account=blog-deploy@${GCP_PROJECT_ID}.iam.gserviceaccount.com
   ```

3. `key.json` の内容を **GitHub → Settings → Secrets and variables → Actions** で新規 Secret を作成し、名前を `GCP_SA_KEY`、値に JSON 全体を貼り付けて保存。
4. ローカルの `key.json` は削除し、リポジトリにコミットしない。

---

## 3. Artifact Registry の作成

### 3.1 やること

- [ ] Docker 形式の Artifact Registry リポジトリを 1 つ作成する

### 3.2 詳細手順

```bash
export GCP_PROJECT_ID=your-project-id
export REGION=asia-northeast1

gcloud artifacts repositories create blog-repo \
  --project=$GCP_PROJECT_ID \
  --repository-format=docker \
  --location=$REGION \
  --description="Blog API container images"
```

- リポジトリ名は `blog-repo` のままにすると、既存の `.github/workflows/deploy-api.yml` のイメージパスと一致します。
- 別名にする場合は、ワークフロー内の `blog-repo` をその名前に合わせて変更してください。

---

## 4. Cloud SQL (MySQL) の作成とマイグレーション

**Terraform で実施する場合**: 4・5・6 を一括で管理する場合は [terraform/README.md](../terraform/README.md) を参照し、`terraform/` で Cloud SQL・Secret Manager・Cloud Run を作成できます。以下は手動での手順です。

### 4.1 やること

- [ ] Cloud SQL for MySQL インスタンスを作成する
- [ ] インスタンスに `blog` データベースを作成する
- [ ] マイグレーションを実行してスキーマを適用する
- [ ] （任意）本番ではプライベート IP と VPC コネクタを検討する

### 4.2 詳細手順（2026年3月時点）

1. **インスタンス作成（コンソール）**
   - [Cloud SQL](https://console.cloud.google.com/sql) → 「インスタンスを作成」→ **MySQL** を選択
   - **MySQL のバージョン**: 8.4（LTS 推奨）
   - **マシンタイプ**: 開発なら「共有コア」、本番なら「専用コア」を選択
   - **ストレージ**: 20 GB 以上（必要に応じて自動増量を有効化）
   - **接続**: 開発では「パブリック IP」で十分。本番でプライベート IP を使う場合は「プライベート IP」を有効にし、VPC と割り当てられた IP 範囲を設定
   - ルートパスワードを設定し、接続名（`PROJECT:REGION:INSTANCE`）を控える

2. **データベース `blog` の作成**
   - 作成したインスタンスを開く → 「データベース」→「データベースを作成」→ 名前: `blog`

3. **接続情報の確認**
   - 「接続」タブで「このインスタンスへの接続」の接続名（例: `myblog-prod:asia-northeast1:blog-mysql`）を確認
   - パブリック IP を使う場合: `HOST` は「このインスタンスの IP アドレス」、ポートは `3306`
   - 接続文字列の例（Go 用）:
     - パブリック IP: `USER:PASSWORD@tcp(IP:3306)/blog?parseTime=true`
     - Cloud Run から接続する場合（後述）: Unix ソケット `PROJECT:REGION:INSTANCE` を使う

4. **マイグレーションの実行**
   - ローカルから接続する場合（Cloud SQL Auth Proxy 推奨）:
     - [Cloud SQL Auth Proxy](https://cloud.google.com/sql/docs/mysql/connect-auth-proxy) をインストールし、プロキシ経由で `localhost:3306` に接続
     - [golang-migrate](https://github.com/golang-migrate/migrate) をインストール後:

     ```bash
     migrate -path backend/db/migrations \
       -database "mysql://USER:PASSWORD@tcp(localhost:3306)/blog?parseTime=true" \
       up
     ```

   - 接続ユーザは Cloud SQL の「ユーザー」で作成したもの（ルートでも可。本番では専用ユーザを推奨）

5. **（本番）Cloud Run から Cloud SQL へ接続する場合**
   - Cloud Run には **Cloud SQL の接続** を追加する方法が公式で推奨されています（自動で Unix ソケットがマウントされ、IAM で認証も可能）
   - デプロイ時に `--add-cloudsql-instances=PROJECT:REGION:INSTANCE` を指定する（後述「6. Cloud Run へのデプロイ」）
   - プライベート IP のみのインスタンスの場合は、**Serverless VPC Access コネクタ** を作成し、Cloud Run に `--vpc-connector` でそのコネクタを指定する必要があります（[Connecting to Private Cloud SQL from Cloud Run](https://cloud.google.com/sql/docs/mysql/connect-run) を参照）

---

## 5. Secret Manager の作成

**Terraform で実施する場合**: [terraform/README.md](../terraform/README.md) を参照（4 とあわせて実行）。

### 5.1 やること

- [ ] Cloud Run に渡すシークレットを Secret Manager に登録する
- [ ] 少なくとも `DATABASE_DSN` と `ADMIN_API_KEY` を作成する

### 5.2 詳細手順

1. **DATABASE_DSN**
   - Cloud SQL の接続文字列をそのまま格納します。
   - **パブリック IP の場合**（ローカルや Cloud Run から TCP で接続）:

     ```bash
     echo -n 'USER:PASSWORD@tcp(INSTANCE_IP:3306)/blog?parseTime=true' | \
       gcloud secrets create DATABASE_DSN --data-file=- --project=$GCP_PROJECT_ID
     ```

   - **Cloud Run で Unix ソケットを使う場合**（推奨）:
     - 接続名を `MYPROJECT:REGION:INSTANCE` とすると、アプリ内では `USER:PASSWORD@unix(/cloudsql/MYPROJECT:REGION:INSTANCE)/blog?parseTime=true` のような形式になります（使用する Go ドライバの仕様に合わせてください。`go-sql-driver/mysql` では `/cloudsql/CONNECTION_NAME` をホストに指定）

2. **ADMIN_API_KEY**

   ```bash
   echo -n 'your-secure-admin-api-key' | \
     gcloud secrets create ADMIN_API_KEY --data-file=- --project=$GCP_PROJECT_ID
   ```

3. **Cloud Run のサービスアカウントに Secret アクセス権を付与**
   - Cloud Run はデフォルトで「Compute Engine のデフォルトサービスアカウント」などで動くため、その SA に `roles/secretmanager.secretAccessor` を付与するか、カスタム SA を使いその SA に付与します。

   ```bash
   export PROJECT_NUMBER=$(gcloud projects describe $GCP_PROJECT_ID --format='value(projectNumber)')
   gcloud secrets add-iam-policy-binding DATABASE_DSN \
     --project=$GCP_PROJECT_ID \
     --member="serviceAccount:${PROJECT_NUMBER}-compute@developer.gserviceaccount.com" \
     --role="roles/secretmanager.secretAccessor"
   gcloud secrets add-iam-policy-binding ADMIN_API_KEY \
     --project=$GCP_PROJECT_ID \
     --member="serviceAccount:${PROJECT_NUMBER}-compute@developer.gserviceaccount.com" \
     --role="roles/secretmanager.secretAccessor"
   ```

---

## 6. Cloud Run へのデプロイ

**Terraform で実施する場合**: [terraform/README.md](../terraform/README.md) を参照（4・5 とあわせて実行）。イメージを push したうえで `terraform apply` でデプロイ可能です。

### 6.1 やること

- [ ] リポジトリルートから `backend/Dockerfile` でイメージをビルドし、Artifact Registry に push する
- [ ] Cloud Run にサービスをデプロイし、シークレットと（必要なら）Cloud SQL 接続を設定する
- [ ] 発行されたサービス URL を控える

### 6.1.1 既存サービスのイメージを手動で更新する

1. [Terraform の切り替え手順](../terraform/README.md#3-cloud-sql-の準備と既存環境の切り替え)に沿って現行リビジョンに永続ストレージを設定し、マイグレーションを適用します。通常のイメージ更新とマイグレーションはセクション 8.3 の CI が担当します。
2. 手動で更新する場合は、対象のプロジェクトとリージョンを設定し、リポジトリルートでイメージをビルドして push します。

   ```bash
   export GCP_PROJECT_ID=your-project-id
   export REGION=asia-northeast1
   make docker-api
   ```

3. 既存サービスにはイメージのみを指定します。DSN の参照バージョンと、ストレージ・AI の設定は既存リビジョンから引き継ぎます。

   ```bash
   gcloud run deploy blog-backend \
     --project="$GCP_PROJECT_ID" --region="$REGION" \
     --image="$REGION-docker.pkg.dev/$GCP_PROJECT_ID/blog-repo/blog-api:latest"
   SERVICE_URL=$(gcloud run services describe blog-backend \
     --project="$GCP_PROJECT_ID" --region="$REGION" --format='value(status.url)')
   curl --fail "$SERVICE_URL/ready"
   ```

4. 新しいイメージの起動を確認後、Terraform で `/ready` の起動プローブと h2c を設定します。既存サービスを新しく Terraform 管理に入れるときは[取り込み手順](terraform-import-blog-backend.md)も確認してください。

### 6.1.2 イメージのローカルビルド・実行で確認する（push 前の検証）

デプロイ前に、同じ Docker イメージをローカルで動かして `/health` 等が返ることを確認する手順です。

1. **イメージをビルド**（リポジトリルートで）:

   ```bash
   make docker-build-api-local
   ```

   - タグは `blog-api:local`。`--platform linux/amd64` でビルドする（Cloud Run と同じ）。

2. **コンテナを起動**（別ターミナルでも可）:

   ```bash
   make docker-run-api-local
   ```

   - ポート `8080` で待ち受けます。`DATABASE_DSN` 未設定時は `/health` が 200、`/ready` が 503 を返します。

3. **動作確認**（起動したターミナルとは別のターミナルで）:

   ```bash
   curl -sS http://127.0.0.1:8080/health
   # => ok
   curl -sS -o /dev/null -w "%{http_code}\n" http://127.0.0.1:8080/
   # => 404（アプリの 404。コンテナには届いている）
   ```

   - 停止はコンテナ起動中のターミナルで `Ctrl+C`。

**DB 付きでローカル実行する場合**（Cloud SQL Proxy 等で DB を用意しているとき）:

   ```bash
   docker run --rm -p 8080:8080 \
     -e DATABASE_DSN="user:pass@tcp(host.docker.internal:3306)/blog?parseTime=true" \
     -e ADMIN_API_KEY="dummy-for-local" \
     blog-api:local
   ```

### 6.2 詳細手順

1. **ローカルでイメージをビルド・push する場合**
   - **Artifact Registry のイメージ名**（例: `blog-api:latest`）と **Cloud Run サービス名**（本番推奨: `blog-backend`）は別。以下の `blog-api` はイメージタグ。
   - リポジトリのルートで実行（コンテキストはルート、Dockerfile は `backend/Dockerfile`）:

   ```bash
   export GCP_PROJECT_ID=your-project-id
   export REGION=asia-northeast1
   docker build -t ${REGION}-docker.pkg.dev/${GCP_PROJECT_ID}/blog-repo/blog-api:latest -f backend/Dockerfile .
   gcloud auth configure-docker ${REGION}-docker.pkg.dev --quiet
   docker push ${REGION}-docker.pkg.dev/${GCP_PROJECT_ID}/blog-repo/blog-api:latest
   ```

2. **Cloud Run にデプロイ（本番推奨: サービス名 `blog-backend`）**
   - **PORT は env に渡さない**（予約名。Cloud Run が自動設定する）。
   - 新規サービスを手動で作成する場合の GCS 例です。先にマイグレーション、API 専用 DB ユーザーとシークレット、Cloud SQL の接続権限、バケットと書込権限を用意します。R2 の設定値は 6.6 を参照してください。

   ```bash
   export GCP_PROJECT_ID=your-project-id
   export REGION=asia-northeast1
   export CONNECTION_NAME=$GCP_PROJECT_ID:$REGION:blog-mysql

   gcloud run deploy blog-backend \
     --project=$GCP_PROJECT_ID \
     --region=$REGION \
     --image=$REGION-docker.pkg.dev/$GCP_PROJECT_ID/blog-repo/blog-api:latest \
     --platform=managed \
     --allow-unauthenticated \
     --port=8080 --use-http2 \
     --startup-probe='httpGet.path=/ready,periodSeconds=10,timeoutSeconds=2,failureThreshold=24' \
     --add-cloudsql-instances=$CONNECTION_NAME \
     --update-secrets="DATABASE_DSN=DATABASE_DSN:${API_DSN_VERSION:?API 用 DSN のバージョンを指定},ADMIN_API_KEY=ADMIN_API_KEY:latest" \
     --update-env-vars="GOOGLE_CLOUD_PROJECT=$GCP_PROJECT_ID,GOOGLE_CLOUD_LOCATION=us-east5,MEDIA_STORAGE=gcs,GCS_MEDIA_BUCKET=${GCS_MEDIA_BUCKET:?作成済みバケットを指定}"
   ```

   - デプロイ完了時に **Service URL** が表示される（例: `https://blog-backend-PROJECT_NUMBER.asia-northeast1.run.app`）。
   - `DATABASE_DSN` の Secret 値は、ホストを Unix ソケット用（`/cloudsql/CONNECTION_NAME` 等）にした DSN にしておく。

3. **サービス URL の確認とヘルスチェック**
   - URL 取得:  
     `gcloud run services describe blog-backend --project=$GCP_PROJECT_ID --region=$REGION --format='value(status.url)'`
   - **生存確認**: 本番では **`/health`** を使用する（推奨）。**`/healthz` は Cloud Run で使えない**。Google Cloud の [Known issues - Reserved URL paths](https://cloud.google.com/run/docs/known-issues#reserved_url_paths) によれば、**末尾が `z` で終わるパスは予約**されており使用不可。衝突を避けるため **末尾が `z` のパスは避ける**ことが推奨されている。そのためアプリでは `/health` を用意し、ヘルスチェック・動作確認は `/health` を使う。
     - `curl -sS "https://blog-backend-PROJECT_NUMBER.asia-northeast1.run.app/health"` → **`ok`** が返れば API は生きている。
     - ルート **`/`** で `404 page not found`（text/plain）とアプリのヘッダーが返る場合も、コンテナには届いている。
   - 同一オリジンの `/api` を利用するフロントでは、プロキシの転送先に応答を確認した Cloud Run サービス URL を指定します。
   - 本番の `NEXT_PUBLIC_API_URL` は同一オリジンの絶対 URL `https://tattsum.com/api` とし、取得した Cloud Run の URL を同一オリジンプロキシの転送先に指定します。Server Component の取得は相対 URL を解決できないため、`/api` だけにはしません（[7.6](#76-手順-4-環境変数と-wrangler-設定) と同じ値）。

### 6.3 管理ユーザー（seed）の作成

管理画面（`/admin`）でメール・パスワードでログインするための**初回管理者ユーザー**を 1 件登録する手順です。`backend/cmd/seed` が `users` テーブルに bcrypt ハッシュで INSERT します。

**前提**: Cloud SQL のマイグレーションが完了しており、**migrate ユーザーに `blog`  DB への権限が付与済み**（[8.3 の「migrate に権限付与」](#83-デプロイ時のマイグレーションci-で実行) を参照）であること。

1. **Cloud SQL Auth Proxy を起動する**（別ターミナルで起動したままにする）

   ```bash
   export GCP_PROJECT_ID=your-project-id
   export REGION=asia-northeast1
   export CONNECTION_NAME=$GCP_PROJECT_ID:$REGION:blog-mysql
   # プロキシをインストールしていない場合: https://cloud.google.com/sql/docs/mysql/connect-auth-proxy#install
   cloud-sql-proxy --port 3306 $CONNECTION_NAME
   ```

   - 接続名は `terraform output cloud_sql_connection_name` でも確認可能。

2. **環境変数を設定し、seed を実行する**（リポジトリルートで）

   - **migrate のパスワード**: Terraform の `terraform.tfvars` の **`db_root_password`** と同じ値（Terraform の `google_sql_user.migrate` で同じパスワードを設定している）。
   - **DSN 形式**: go-sql-driver/mysql は **`mysql://` スキーム非対応**のため、**`migrate:パスワード@tcp(127.0.0.1:3306)/blog?parseTime=true`** のように先頭に `mysql://` を付けないこと。付けるとユーザー名が `mysql` と解釈され `Access denied for user 'mysql'@'...'` になる。
   - **パスワードに `+` が含まれる場合**: **シェルからシングルクォートで渡すときは `+` をそのまま**でよい（`export DATABASE_DSN='migrate:パスワード@tcp(...)'`）。`%2B` にするとドライバがデコードせずそのまま送り、認証に失敗することがある。URL エンコードが必要なのはマイグレーション CLI に渡す接続 URL です。

   ```bash
   export DATABASE_DSN='migrate:ここにdb_root_passwordを入れる@tcp(127.0.0.1:3306)/blog?parseTime=true'
   export SEED_ADMIN_EMAIL='admin@example.com'
   export SEED_ADMIN_PASSWORD='8文字以上のパスワード'
   # 任意: 表示名
   export SEED_ADMIN_DISPLAY_NAME='管理者'

   go run ./backend/cmd/seed
   ```

   - **SEED_ADMIN_PASSWORD** は 8 文字以上必須。既に同じメールのユーザーがいる場合は「user already exists」と表示され、INSERT はスキップされる。
   - 成功時は `created admin user: admin@example.com (id=...)` と表示される。

3. **管理画面でログイン**
   - フロント（本番またはローカル）の `/admin` で、上記のメールとパスワードでログインできる。

### 6.4 Vertex AI（Gemini）で要約・下書き支援を有効にする（任意）

管理画面の「本文から要約を生成」「下書き支援」は、**Cloud Run に `GOOGLE_CLOUD_PROJECT` が入っていれば** Vertex 上の Gemini を使う。未設定のままならローカル要約／プレースホルダにフォールバックする。

- **Terraform 利用時**: 実行サービスアカウントの Vertex 権限とプロジェクトを設定します。Gemini は `vertex_gemini_location`（省略時はアプリの `us`）、Claude は `vertex_claude_location`（既定 `us-east5`）でロケーションを指定します。
- **手動デプロイ時**: 次を追加する。
  - `--update-env-vars="GOOGLE_CLOUD_PROJECT=$GCP_PROJECT_ID"` でプロジェクトを指定します。Gemini のリージョンを上書きする場合は `VERTEX_GEMINI_LOCATION` を追加します。
  - 実行 SA に `roles/aiplatform.user` を付与:

    ```bash
    gcloud projects add-iam-policy-binding $GCP_PROJECT_ID \
      --member="serviceAccount:${PROJECT_NUMBER}-compute@developer.gserviceaccount.com" \
      --role="roles/aiplatform.user"
    ```

- Gemini のモデルとロケーションを上書きするときは `VERTEX_GEMINI_MODEL` と `VERTEX_GEMINI_LOCATION` を指定します。既定は `gemini-3.5-flash-lite` と `us` です。利用するモデルが対象ロケーションで提供されていることを Model Garden で確認します。

#### 6.4.1 利用可能な Gemini モデルを一次情報で確認する（Model Garden）

Model Garden の Publisher モデル一覧は REST の `v1beta1/publishers/{publisher}/models` で確認できる（公式: Vertex AI `publishers.models.list`）。

ローカルで叩く場合、ユーザーの ADC は quota project が必要になるため、先に設定する:

```bash
gcloud auth application-default login
gcloud auth application-default set-quota-project $GCP_PROJECT_ID
```

一覧取得（例: us-central1）:

```bash
ACCESS_TOKEN="$(gcloud auth application-default print-access-token)"
curl -sS \
  -H "Authorization: Bearer ${ACCESS_TOKEN}" \
  -H "X-Goog-User-Project: $GCP_PROJECT_ID" \
  "https://us-central1-aiplatform.googleapis.com/v1beta1/publishers/google/models?pageSize=200" \
  | jq -r '.publisherModels[]
    | select(.name | test("models/gemini-"))
    | [.name, .versionId] | @tsv'
```

`publishers/google/models/gemini-3.5-flash-lite` のように出た末尾（`gemini-3.5-flash-lite`）を `VERTEX_GEMINI_MODEL` に指定する。

### 6.5 Vertex AI 上の Claude を使う（任意）

Gemini の代わりに **Partner モデル（Claude）** を使う場合:

- Cloud Run に `AI_PROVIDER=vertex-claude`（または `claude`）を指定します。`GOOGLE_CLOUD_PROJECT` と実行サービスアカウントの `roles/aiplatform.user` は Gemini と共通です。
- Claude の既定モデルは `claude-sonnet-4-6`、既定ロケーションは `us-east5` です。明示指定には `VERTEX_CLAUDE_MODEL` と `GOOGLE_CLOUD_LOCATION` を使います。旧モデルを明示指定している環境では利用可能なモデル・リージョンへ更新してください。[Google Cloud の Sonnet 4.6 対応リージョン](https://docs.cloud.google.com/gemini-enterprise-agent-platform/models/partner-models/claude/sonnet-4-6)
- 実装は `anthropic-sdk-go` の Vertex オプション（ADC）。本番では Claude が有効なリージョンを選ぶこと。

#### 6.5.0 管理画面から Gemini / Claude を切り替える

管理画面 `/admin` のナビゲーションにある **「AI」プルダウン**から、記事編集時の要約・下書き支援に使うプロバイダを選択できる。

- `サーバーの既定`: `X-AI-Provider` を送らず、サーバー側の `AI_PROVIDER` 設定を使用します。
- `Gemini`: `X-AI-Provider: gemini` を送ります。
- `Claude`: `X-AI-Provider: claude` を付与し、Vertex Claude が有効ならそちらを利用

選択状態はブラウザの `sessionStorage`（キー: `blog-ai-provider`）に保存され、ページをまたいでも同一ブラウザ内では継続される。ログアウトするとセッションとあわせてクリアされる。

#### 6.5.1 利用可能な Claude モデルを一次情報で確認する（Model Garden）

```bash
ACCESS_TOKEN="$(gcloud auth application-default print-access-token)"
curl -sS \
  -H "Authorization: Bearer ${ACCESS_TOKEN}" \
  -H "X-Goog-User-Project: $GCP_PROJECT_ID" \
  "https://us-east5-aiplatform.googleapis.com/v1beta1/publishers/anthropic/models?pageSize=200" \
  | jq -r '.publisherModels[]
    | select(.name | test("models/claude-"))
    | [.name, .versionId] | @tsv'
```

末尾（例: `claude-sonnet-4-6`）を `VERTEX_CLAUDE_MODEL` に指定する。Model Garden 上で `requestAccess` が出るモデルは、コンソールの指示に従ってアクセス申請が必要。

Cloud Run ログにモデルの利用権限や所在に関するエラーが出た場合は、対象リージョンで利用可能なモデル ID とプロジェクトの利用権限を確認します。モデルを変更するときは `vertex_claude_model` を設定して `terraform apply` します。

### 6.6 メディアアップロードを GCS または R2 で永続化する

Cloud Run の API 起動には `MEDIA_STORAGE=gcs` または `r2` と、選択したストレージの接続設定が必要です。ローカルファイルはリビジョン間で共有されません。既存サービスは新イメージを適用する前に、ストレージの設定と既存画像の移行状況を確認してください。

#### GCS を選ぶ場合

- **GCS バケットを作成**（例: `blog-media`）:

  ```bash
  gcloud storage buckets create gs://blog-media --location=asia-northeast1
  ```

- **バケットを公開読取にする**（記事・サムネイルを読者が参照するため）:
  - [Making data public](https://cloud.google.com/storage/docs/access-control/making-data-public) に従い、Uniform bucket-level access で `allUsers` に `roles/storage.objectViewer` を付与するか、オブジェクトごとに ACL を設定する。
  - コンソール: バケット → 権限 → プリンシパルに `allUsers`、ロールに「ストレージ オブジェクトの閲覧者」を追加。
- **Cloud Run の実行サービスアカウントに書込権限を付与**:

  ```bash
  gcloud projects add-iam-policy-binding $GCP_PROJECT_ID \
    --member="serviceAccount:${PROJECT_NUMBER}-compute@developer.gserviceaccount.com" \
    --role="roles/storage.objectCreator"
  ```

  - バケット単位で付与する場合は、バケットの IAM で上記 SA に「ストレージ オブジェクト作成者」を付与。
- **Cloud Run に環境変数を追加**:
  - `MEDIA_STORAGE=gcs`
  - `GCS_MEDIA_BUCKET=blog-media`（作成したバケット名）
  - **Terraform で Cloud Run を管理している場合**: [terraform/README.md](../terraform/README.md) を参照し、`terraform.tfvars` に `media_storage = "gcs"` と `gcs_media_bucket = "blog-media"` を設定して `terraform apply` する。
- 再デプロイ後、管理画面からアップロードすると URL は `https://storage.googleapis.com/blog-media/xxx` となり永続します。

#### GCS をカスタムドメイン（例: asset.tattsum.com）で配信する場合

R2 のカスタムドメインで Error 1014 が出る場合、GCS + GCP Load Balancer で同じドメインを使うと 1014 を避けられます（Cloudflare の DNS が「別 Cloudflare ゾーン」ではなく GCP の LB を指すため）。

1. 上記のとおり GCS バケットを作成・公開読取・Cloud Run に書込権限を付与する。
2. **GCP で HTTP(S) Load Balancer を構成**:
   - バックエンド: **Backend bucket** で上記 GCS バケットを指定。
   - **静的 IP を予約**（グローバル）。転送ルールで HTTPS を有効にし、**カスタムドメイン**（例: `asset.tattsum.com`）のホストルールを追加。証明書は Google 管理で `asset.tattsum.com` を追加する。
   - 手順の概要は [GCP: Setting up a load balancer with a backend bucket](https://cloud.google.com/storage/docs/hosting-static-website#lb) を参照。
3. **Cloudflare DNS**: `asset.tattsum.com` を **A レコード** で上記 Load Balancer の静的 IP に向ける（プロキシ有効でも可。GCP 向きのため 1014 は発生しない）。
4. **Cloud Run に `GCS_PUBLIC_BASE_URL` を追加**:
   - 値は `https://asset.tattsum.com`（末尾スラッシュなし）。アップロード API が返す URL がこのベース + オブジェクトキーになる。
   - Terraform の場合: `terraform.tfvars` に `gcs_public_base_url = "https://asset.tattsum.com"` を追加して `terraform apply` する。

#### R2 を選ぶ場合

- **Cloudflare ダッシュボード**で [R2](https://dash.cloudflare.com/?to=/:account/r2) を開き、**Create bucket** でバケットを作成（例: `blog-media`）。
- **R2 API トークン**を発行: **R2** → **Manage R2 API Tokens** → **Create API token**。権限は「Object Read & Write」、バケットは作成したバケットに限定可能。発行後に **Access Key ID** と **Secret Access Key** を控える。
- **パブリックアクセス**のいずれかを設定:
  - **r2.dev サブドメイン**: バケット設定で「Public development URL」を有効にすると Cloudflare が URL（例: `https://pub-xxxx.r2.dev`）を発行。開発・小規模向け。
  - **カスタムドメイン**: 同一 Cloudflare アカウント内のゾーンをバケットに接続（例: `https://media.example.com`）。本番推奨。
- **Cloud Run に環境変数を追加**:
  - `MEDIA_STORAGE=r2`
  - `R2_ACCOUNT_ID`（Cloudflare アカウント ID。ダッシュボードの URL や Overview で確認）
  - `R2_ACCESS_KEY_ID` と `R2_SECRET_ACCESS_KEY` は、上記トークンのアクセスキー ID と秘密鍵を個別の Secret Manager バージョンに保存して参照します。実行サービスアカウントには各シークレットの `roles/secretmanager.secretAccessor` を付与します。
  - `R2_BUCKET`（バケット名、例: `blog-media`）
  - `R2_PUBLIC_BASE_URL`（公開 URL のベース。r2.dev の場合は「Public development URL」の値、カスタムドメインの場合はその URL。末尾スラッシュなし）
  - **Terraform で Cloud Run を管理している場合**: `terraform.tfvars` に `media_storage = "r2"` と R2 用変数（`r2_account_id`, `r2_access_key_id`, `r2_secret_access_key`, `r2_bucket`, `r2_public_base_url`）を設定して `terraform apply` する。例は [terraform/terraform.tfvars.example](../terraform/terraform.tfvars.example) を参照。
- 再デプロイ後、管理画面からアップロードすると、設定した公開 URL ベース + オブジェクトキーで永続します。

#### R2 を `tattsum.com/asset` で配信する（Worker プロキシ）

`asset.tattsum.com` のカスタムドメインで Error 1014 が解消しない場合でも、R2 自体は問題なく使えるケースが多い。その場合は、**Cloudflare Worker で `tattsum.com/asset/*` を R2 にプロキシする**構成にすると、URL を統一しつつ 1014 を回避できる。

1. **R2 バケットの Public development URL を有効化**（一時的に r2.dev を使う。Rate limit を超えるほどの大規模トラフィックではない前提）:

   - R2 ダッシュボード → 対象バケット（例: `blog-media`）→ **Settings** → **Public Development URL** → **Enable**。
   - 表示された URL（例: `https://pub-xxxx.r2.dev`）を控える。

2. **R2 向けの Cloudflare Worker を用意**（例: `blog-asset-proxy`）:

   - すでに API 用に `tattsum.com/api/*` を Cloud Run にプロキシする Worker を使っているので、同様に `tattsum.com/asset/*` を R2 にプロキシする。
   - Worker の疑似コード例:

     ```js
     const R2_BASE = "https://pub-xxxx.r2.dev"; // 実際の Public development URL に置き換え

     export default {
       async fetch(request, env, ctx) {
         const url = new URL(request.url);
         // /asset/xxx.png → xxx.png
         const key = url.pathname.replace(/^\/asset\//, "");
         if (!key) {
           return new Response("Not Found", { status: 404 });
         }
         const r2Url = new URL(R2_BASE);
         r2Url.pathname = "/" + key;
         r2Url.search = url.search;
         // 画像配信なので GET / HEAD のみ許可（POST 等は拒否）
         if (request.method !== "GET" && request.method !== "HEAD") {
           return new Response("Method Not Allowed", { status: 405 });
         }
         const res = await fetch(r2Url.toString(), {
           method: request.method,
           headers: request.headers,
         });
         return res;
       },
     };
     ```

   - Cloudflare ダッシュボード → **Workers & Pages** → 新規 Worker を作成し、上記コードをデプロイする。

3. **Worker のルートを設定**:

   - Worker の **Triggers / Routes** で `tattsum.com/asset/*` を追加し、`custom_domain: true` で有効化する（Pages / Worker のルート設定パターンは `wrangler.jsonc` の `routes` と同様）。

4. **バックエンドの `R2_PUBLIC_BASE_URL` を `https://tattsum.com/asset` に変更**:

   - `terraform.tfvars` の `r2_public_base_url` を `https://tattsum.com/asset` に変更し、`terraform apply` する。
   - 以後、`POST /upload` は `https://tattsum.com/asset/<オブジェクトキー>` を返し、ブラウザから見ると API と同じオリジン（`tattsum.com`）で画像を配信できる。

5. **既存の `asset.tattsum.com` URL をどうするか**:

   - 既に発行済みの `https://asset.tattsum.com/...` は 1014 のままなので、必要に応じて記事編集画面からサムネイルや本文内画像を再アップロードし、`https://tattsum.com/asset/...` の URL に差し替える。

この構成では、**R2 のエグレス無料**はそのままに、URL を `tattsum.com` ドメイン配下に統一できる。

#### R2 カスタムドメインで Error 1014（CNAME Cross-User Banned）が出る場合

画像 URL（例: `https://asset.tattsum.com/xxx.png`）にアクセスすると 403 と Error 1014 が返る場合、[Cloudflare 公式](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/cloudflare-1xxx-errors/error-1014/)では次の原因が挙げられています。

1. **ゾーン hold（Zone Hold）**: カスタムドメインのゾーン（例: `tattsum.com`）に [Zone Hold](https://developers.cloudflare.com/fundamentals/account/account-security/zone-holds/) が有効だと、R2 用サブドメインが有効化されず 1014 になる。**対処**: Cloudflare ダッシュボードで該当ゾーン → セキュリティ／アカウント設定から Zone Hold を解除する（Enterprise プランで利用している場合など）。
2. **ゾーンが banned**: フィッシング報告や未払いなどでゾーンが制限されている。**対処**: [Abuse 報告](https://developers.cloudflare.com/fundamentals/reference/report-abuse/complaint-types/)の有無を確認し、必要なら審査依頼。未払いインボイスがあれば [支払い](https://developers.cloudflare.com/billing/pay-invoices-overdue-balances/)を完了する。
3. **別アカウントのゾーン**: CNAME 先が別 Cloudflare アカウントのゾーンの場合、デフォルトでは禁止。**対処**: R2 バケットとカスタムドメインのゾーンが**同一アカウント**であることを確認。別アカウントで運用している場合は [Cloudflare for SaaS](https://developers.cloudflare.com/cloudflare-for-platforms/cloudflare-for-saas/) の利用を検討。

同一アカウントで Zone Hold も問題ない場合でも 1014 が出る場合は、Cloudflare サポートまたはアカウント担当に問い合わせることを推奨します。暫定対応として、`r2_public_base_url` を **r2.dev の Public development URL**（例: `https://pub-xxxx.r2.dev`）に変更すると画像は表示されます（レート制限あり・開発用途向け）。

既に壊れた画像は、該当記事を編集してサムネイルを再アップロードするか、サムネイル欄を空にして保存してください。詳細は [post-thumbnail-and-media.md](post-thumbnail-and-media.md) の「5.5 本番環境（Cloud Run 等）での注意」を参照。

---

## 7. Cloudflare Pages の設定（手動）

Cloudflare Pages は Terraform での管理が難しいため、ここではダッシュボードでの手動設定手順を詳細に記載します。

### 7.1 やること

- [ ] Cloudflare ダッシュボードで Pages プロジェクトを作成し、Git リポジトリと接続する
- [ ] モノレポ用にルートディレクトリ・ビルドコマンド・ビルド出力ディレクトリを設定する
- [ ] **`NEXT_PUBLIC_API_URL`** は **リポジトリ**（`frontend/.env.production` と `frontend/wrangler.jsonc`）で管理する。Cloudflare ダッシュボードの「変数とシークレット」には **設定しない**（リポジトリを正とし、デプロイのたびに変更不要にする）。
- [ ] （任意）カスタムドメインを設定する

### 7.2 前提（事前に用意するもの）

- Cloudflare アカウント（[dash.cloudflare.com](https://dash.cloudflare.com/) でサインアップ可）
- GitHub に本リポジトリ（または fork）が push 済みであること
- **6. Cloud Run** まで完了し、Cloud Run のサービス URL を控えていること（例: `https://blog-backend-PROJECT_NUMBER.asia-northeast1.run.app`）。この URL を後で環境変数に設定します。

### 7.3 手順 1: Pages プロジェクトの作成と Git 接続

1. [Cloudflare Dashboard](https://dash.cloudflare.com/) にログインする。
2. 左サイドバーで **Workers & Pages** をクリックする。
3. **Create** ボタンをクリックし、**Pages** を選択する。
4. **Connect to Git** を選択する。
5. **GitHub** が表示されたら **Connect GitHub** をクリックし、表示される手順に従って GitHub と連携する（初回のみ。Organization の場合は「All repositories」または対象リポジトリへのアクセスを許可する）。
6. リポジトリ一覧から **Tattsum/blog**（または自分の fork の名前）を選択する。
7. **Begin setup** をクリックする。
8. 次の「7.4 ビルド設定」の画面に進む。

### 7.4 手順 2: ビルド設定（モノレポ・Next.js）

このリポジトリはモノレポのため、**ルートディレクトリを `frontend` に変更**する必要があります。

1. **Project name**  
   - 任意（例: `blog` や `myblog`）。サブドメインは `プロジェクト名.pages.dev` になる。

2. **Production branch**  
   - `main` のままにする（本番デプロイ対象のブランチ）。

3. **Build configuration** で **Framework preset**  
   - **Next.js** を選択する。  
   - 一覧にない場合は **None** を選び、以降の項目を手動で入力する。

4. **Root directory（重要）**  
   - **Set root directory** にチェックを入れる。  
   - 値に **`frontend`** と入力する。  
   - これにより、ビルドはリポジトリルートではなく `frontend` ディレクトリ直下で実行される。

5. **Build command と Deploy command（OpenNext / Cloudflare Workers の場合・重要）**  
   - 本プロジェクトは **OpenNext**（`@opennextjs/cloudflare`）で Workers にデプロイするため、**`.open-next/worker.js` はデプロイ時に自動作成されません**。  
   - **Build command**: 依存インストールのみでよい場合（Cloudflare が先に `npm clean-install` するなら）**空**で可。手動なら **`npm ci`**。  
   - **Deploy command**: 必ず **`npm run deploy`** を指定する。  
     - `npm run deploy` は `opennextjs-cloudflare build`（Next.js ビルド＋`.open-next` 生成）の後に `opennextjs-cloudflare deploy --env production` を実行する（`wrangler.jsonc` の **`env.production`** の vars を本番に適用するため）。  
     - **`npx wrangler deploy` だけにしていると** `.open-next/worker.js` が存在せず **「The entry-point file at ".open-next/worker.js" was not found」** で失敗する。  
   - 従来の **Next.js（Pages 静的＋Functions）** のみ使う場合は **Build command**: `npm run build`、Deploy は Cloudflare のデフォルトのままでよい。

6. **Build output directory**  
   - **Next.js** プリセットの場合は、Cloudflare の Next.js 統合により自動設定されることが多い。表示されている場合はそのまま。  
   - 手動の場合は、Next.js 13+ App Router では **`.next`** が使われる。静的エクスポート（`output: 'export'`）にしている場合は **`out`** を指定する。  
   - 本プロジェクトはデフォルトの Next.js 設定のため、自動設定または **`.next`** を採用する。

7. **Environment variables**  
   - この段階では追加しなくてよい。**Save** 後、**7.6 手順 4** で環境変数を追加する。

8. **Save and Deploy** をクリックする。  
   - 初回ビルドが開始される。ルートを `frontend` にしているため、`frontend` 内の `package.json` と `next.config.ts` が使われる。

### 7.5 手順 3: Node バージョンを確認する

フロントのビルドには `frontend/.nvmrc` と CI が指定する Node.js 24 系を使います。Cloudflare のビルドログでバージョンを確認し、ビルド設定で Node.js のバージョンを上書きしている場合も 24 系に合わせてください。

### 7.6 手順 4: 環境変数と wrangler 設定

#### wrangler 設定ファイルと本番 URL のリポジトリ管理

リポジトリの `frontend/wrangler.jsonc` に設定を置き、**本番用 API URL もリポジトリで管理**しています。

- `@opennextjs/cloudflare` / `wrangler`（開発依存）の都合で `undici` が脆弱性レンジに入ることがあるため、本リポジトリでは `frontend/package.json` の `overrides` で安全なバージョンに固定する運用を採用しています（`npm audit` の結果を優先）。
- **ローカル用**: `vars.NEXT_PUBLIC_API_URL` に `http://localhost:8080` を記載。
- **本番用**: `frontend/.env.production` と `env.production.vars.NEXT_PUBLIC_API_URL` には `https://tattsum.com/api` を指定します。Cloudflare が同一オリジンの `/api` を Cloud Run に転送します。
- **Cloudflare ダッシュボードの「変数とシークレット」には `NEXT_PUBLIC_API_URL` を設定しない**。設定するとダッシュボードの値が優先され、リポジトリを更新しても反映されない。URL 変更時は `.env.production` と `wrangler.jsonc` の両方を更新し、push して再デプロイする。
- **ドメイン・ルート**: `workers_dev: false` と `preview_urls: false` で、`blog.<アカウント>.workers.dev` とバージョンごとのプレビュー URL を無効にしている。管理画面を守る Cloudflare Access は `tattsum.com` に掛けているので、別のホスト名で同じ Worker を公開しないためである（[Cloudflare Access による管理画面の保護](cloudflare-access.md)）。`routes` にカスタムドメイン（例: `tattsum.com`）を `custom_domain: true` で記載すると、デプロイ時に Cloudflare が DNS と証明書を整備する。
- **`API_ORIGIN`**: 管理画面のログインを中継する先（Cloud Run の URL）。`frontend/.env.production` に書き、OpenNext がビルド時に Worker へ取り込む。`wrangler.jsonc` の `vars` には置かない。2026-12-01 に `vars` へ置いたところ、本番の Worker にトップレベルの `http://localhost:8080` が入り、中継が Cloudflare の error 1003 で失敗した。`next dev` では未設定なら `http://localhost:8080` を使う。Cloud Run のサービス名やプロジェクトを変えて URL が変わったときは、`terraform output cloud_run_url` の値に合わせて `.env.production` を更新し、push して再デプロイする。
- ローカルで `npm run preview` や `npm run deploy` を実行するときは、このファイルが参照されます（`npx wrangler deploy` 単体では `.open-next` が無いため失敗します）。
- `npm run preview` は本番ビルドで動くので、`.env.production` の値を使います。記事の取得、管理 API、管理画面のログインの中継は、すべて本番の API（`https://tattsum.com/api` と Cloud Run）に向かいます。preview の管理画面でのログインや記事の編集は、本番のデータを変えます。手元の API で試すときは `npm run dev` を使います。

#### Cloudflare ダッシュボードの「変数とシークレット」について

**`NEXT_PUBLIC_API_URL` はダッシュボードに設定しない。** リポジトリの `frontend/.env.production` と `frontend/wrangler.jsonc` の `env.production.vars` を正とし、ビルド・デプロイ時にここが使われる。ダッシュボードに同じ変数があるとそちらが優先され、リポジトリを更新しても反映されず、デプロイのたびに手動で変えなければならなくなる。

- 既にダッシュボードに `NEXT_PUBLIC_API_URL` が登録されている場合は **削除**する（Settings → Environment variables / 変数とシークレット → 該当変数を Remove）。
- URL を変更するときは、`frontend/.env.production` と `frontend/wrangler.jsonc` の両方を更新して push し、再デプロイすればよい。

### 7.7 手順 5: 初回デプロイとビルド確認

1. **Deployments** タブで、初回または再デプロイの **Status** が **Success** になるまで待つ。
2. 失敗した場合は **View build logs** を開き、以下を確認する:
   - **Root directory**: `frontend` になっているか。  
   - **Deploy command**: OpenNext 利用時は **`npm run deploy`** になっているか。`npx wrangler deploy` のみだと `.open-next/worker.js was not found` になる。  
   - **Build command**: 依存インストールが行われているか（Cloudflare が事前に `npm clean-install` する場合は Deploy で `npm run deploy` がビルドも実行する）。  
   - **Node のバージョン**: `.nvmrc` がある場合はそのバージョンになっているか。  
   - エラーメッセージ: `MODULE_NOT_FOUND` の場合は依存不足、`Cannot find module 'next'` の場合はルートディレクトリ誤りや `npm install` 不足の可能性がある。
3. 成功したら、**View site** または **Open production URL** で `https://プロジェクト名.pages.dev` を開き、トップページや記事一覧が表示されることを確認する。
4. ブラウザの開発者ツールのネットワークタブで、API リクエストが `NEXT_PUBLIC_API_URL` で設定した Cloud Run の URL に向かっていることを確認する。

### 7.8 手順 6: ドメインとルート（リポジトリ管理）

本プロジェクトでは **`frontend/wrangler.jsonc`** でドメイン・ルートを管理しています。

- **workers.dev**: `workers_dev: false` と `preview_urls: false` により、`blog.<アカウント>.workers.dev` とプレビュー URL では公開しない。本番は `tattsum.com` だけで配信する。
- **カスタムドメイン**: `routes` に `pattern` と `custom_domain: true` を指定（例: `tattsum.com`）。ドメインのゾーンが Cloudflare にあり、`npm run deploy` でデプロイするとルートと証明書が設定される。
- ドメインを追加・変更する場合は `wrangler.jsonc` の `routes` を編集し、push して再デプロイする。ダッシュボードで手動追加する必要はない。

#### 7.8.1 www をルートドメインへリダイレクト（任意）

`www.tattsum.com` を `tattsum.com` に常時リダイレクトしたい場合、Cloudflare の **Redirect Rules** で設定する（[公式例: Redirect from WWW to root](https://developers.cloudflare.com/rules/url-forwarding/examples/redirect-www-to-root/)）。

1. **www の DNS をプロキシ済みにする**  
   Cloudflare ダッシュボード → **tattsum.com** → **DNS** → **レコード**。  
   `www` のレコードが無ければ **レコードの追加** で、名前 `www`、タイプ **CNAME**、ターゲット `tattsum.com`（またはルートの A/AAAA と同じ向き）、**プロキシ ステータス: プロキシ済み**（オレンジの雲）で追加する。
2. **リダイレクトルールを作成**  
   **ルール** → **リダイレクトルール**（または **Rules** → **Redirect Rules**）→ **リダイレクトルールを作成**。
3. **条件**  
   **ワイルドカードパターン** を選び、**リクエスト URL** に `https://www.*` を入力。
4. **リダイレクト先**  
   **ターゲット URL**: `https://${1}`  
   **クエリ文字列を保持**: オン  
   **ステータスコード**: **301（永続的リダイレクト）**
5. **ルール名**（例: `www to root`）を入力し、**デプロイ** する。

これで `https://www.tattsum.com/` や `https://www.tattsum.com/blog/123` が、それぞれ `https://tattsum.com/`・`https://tattsum.com/blog/123` に 301 で転送される。HTTP の `http://www.tattsum.com` にはこのルールは適用されないため、必要なら別ルールで HTTP → HTTPS や `http://www.*` → `https://${1}` を追加する。

### 7.9 トラブルシューティング

| 現象 | 確認・対処 |
| --- | --- |
| ビルドが「ルートで実行されている」ようなエラー | Root directory が `frontend` になっているか確認。Set root directory にチェックが入っているか確認。 |
| `npm run build` で Next が見つからない | ルートが `frontend` か確認。`frontend/package.json` に `next` が入っているか確認。 |
| `.open-next/worker.js` was not found | **Deploy command** を **`npm run deploy`** に変更する。`npx wrangler deploy` だけでは OpenNext のビルドが走らず `.open-next` が作られない。 |
| Cloud Run の URL で `curl /healthz` が Google の 404 HTML | **`/healthz` は Cloud Run の予約パス**（[Known issues - Reserved URL paths](https://cloud.google.com/run/docs/known-issues#reserved_url_paths): 末尾 `z` のパスは使用不可）。**`/health`** を使う（アプリで用意済み）。本番は **`blog-backend`** ・**regional URL** を推奨。 |
| 本番で API に接続できない | `frontend/.env.production` と `frontend/wrangler.jsonc` の本番 URL が `https://tattsum.com/api` で一致していること、Cloudflare の転送先と Cloud Run の `/ready` を確認する。 |
| Node のバージョン不一致 | ビルド環境の Node.js を `frontend/.nvmrc` と同じ 24 系に設定して再デプロイする。 |
| 403 / CORS エラー | Cloud Run 側で CORS が許可されているか、および `NEXT_PUBLIC_API_URL` が正しいか確認。 |
| **POST /upload が 404** | 環境変数（`MEDIA_STORAGE=r2` 等）が入っていても、**動いているコンテナイメージが古い**と `/upload` は登録されない。**GitHub Actions の「Deploy API (Cloud Run)」ワークフローを手動実行**（Actions タブ → Deploy API → Run workflow）して最新コードでイメージをビルド・デプロイする。ローカルで `make docker-api` して push する場合は、Artifact Registry への `artifactregistry.repositories.uploadArtifacts` 権限が必要。 |
| **R2 カスタムドメインで画像が Error 1014（CNAME Cross-User Banned）** | 上記「6.6 R2 を選ぶ場合」直下の **R2 カスタムドメインで Error 1014** の項を参照。Zone Hold の解除、ゾーン制限（フィッシング報告・未払い）の解消、同一アカウント確認。暫定は `r2_public_base_url` を r2.dev の URL に変更。 |

---

## 8. GitHub Actions ワークフロー（OIDC 利用時）

Workload Identity Federation を使う場合、`.github/workflows/deploy-api.yml` では **Secrets に `GCP_SA_KEY` を置かず**、代わりに **Variables** で `GCP_PROJECT_ID` を渡し、`google-github-actions/auth` で OIDC を指定します。

### 8.1 やること

- [ ] 上記「2.2 方法 A」で WIF とサービスアカウントを用意する
- [ ] GitHub の Variables に `GCP_PROJECT_ID`（と任意で `GCP_REGION`）を設定する
- [ ] ワークフローで `workload_identity_provider` と `service_account` を指定する

### 8.2 ワークフロー例（OIDC）

既存の `deploy-api.yml` の「Authenticate to Google Cloud」を次のように差し替えます（プール名・プロバイダ名・サービスアカウントは「2.2」で設定した値に合わせてください）:

```yaml
- name: Authenticate to Google Cloud (OIDC)
  uses: google-github-actions/auth@v3
  with:
    workload_identity_provider: projects/PROJECT_NUMBER/locations/global/workloadIdentityPools/github-actions-pool/providers/github-oidc
    service_account: blog-deploy@GCP_PROJECT_ID.iam.gserviceaccount.com
```

- `PROJECT_NUMBER` は `gcloud projects describe $GCP_PROJECT_ID --format='value(projectNumber)'` で取得
- 先頭の `permissions:` に `id-token: write` が必要です（OIDC トークン発行のため）:

```yaml
jobs:
  deploy-api:
    runs-on: ubuntu-latest
    permissions:
      contents: read
      id-token: write
```

### 8.3 デプロイ時のマイグレーション（CI で実行）

`deploy-api.yml` では、**デプロイ前に** 本番 Cloud SQL に対して `backend/db/migrations` のマイグレーションを CI 上で実行します（`paths` に `backend/**` が含まれるため、migrations の変更でもデプロイが走り、その際に migrate が実行されます）。

**CI の Cloud Run デプロイの役割**: `gcloud run deploy` では **イメージ・リージョン・allow-unauthenticated のみ**を指定します。Secret（DATABASE_DSN, ADMIN_API_KEY）・Cloud SQL 接続・環境変数（GOOGLE_CLOUD_PROJECT 等）は **Terraform（`terraform/cloudrun.tf`）が唯一のソース・オブ・トゥルース**のため、CI では上書きしません。初回または設定変更時は `terraform apply` で Cloud Run を更新し、以降の push では CI がイメージだけ差し替えます。

#### 必要な設定

1. [Terraform の導入手順](../terraform/README.md#3-cloud-sql-の準備と既存環境の切り替え)に沿って Cloud SQL と DB ユーザーを用意します。CI は `migrate`、Cloud Run は `blog_api` を使います。既存環境では Cloudflare の本番自動公開を一時停止し、DB → 新しい API への全量切り替え → Terraform の設定反映・全量確認 → UI 公開の順で進めます。開いていた管理画面を再読み込みし、再ログインしてください。
2. GitHub Actions の Secrets に次のどちらかを設定します。
   - `MIGRATION_PASSWORD` は `migrate` ユーザーのパスワードです。Terraform の `db_root_password`（省略時は同名の sensitive output）をそのまま指定します。ワークフローが接続 URL 用にエンコードします。
   - `MIGRATION_DSN` は接続 URL 全体を指定する場合に使います。例は `mysql://migrate:PASSWORD@tcp(127.0.0.1:3306)/blog?parseTime=true` です。パスワード中の記号は URL エンコードしてください。`db_name` を変更した環境ではこの方法で接続先 DB を指定します。`MIGRATION_PASSWORD` が設定されているとそちらが優先されます。
3. デプロイ用サービスアカウントに `roles/cloudsql.client` を付与して、Cloud SQL Auth Proxy から接続できるようにします。Cloud Run で API を動かすサービスアカウントの権限は Terraform が設定します。
4. デプロイ先の `CLOUD_RUN_SERVICE_NAME` と Terraform の `cloud_run_service_name` を揃えます。どちらの既定値も `blog-backend` です。

#### 実行順序

CI はデプロイのたびに Cloud SQL Auth Proxy の起動を待ち、DB に記録されたバージョンから `migrate up` を実行します。適用済みならイメージのビルドに進みます。認証情報が未設定の場合やマイグレーションが失敗した場合はそこで終了します。失敗の原因を取り除いてワークフローを再実行してください。

## 9. 動作確認

### 9.1 やること

- [ ] Cloud Run のサービス URL の `/ready` が 200 を返し、API の初期化が完了したことを確認する。プロセスの生存確認には `/health` を使う
- [ ] Cloudflare Pages の URL を開き、トップ・記事一覧が表示されることを確認する
- [ ] フロントから API（記事一覧・検索など）が呼ばれていることを確認する（ブラウザの開発者ツールのネットワークタブなど）
- [ ] 管理画面（`/admin`）にメールとパスワード、または API キーで入り、記事一覧と編集画面を開けることを確認する

### 9.2 CORS

ブラウザから Cloud Run に直接アクセスする場合は、フロントのオリジンを `CORS_ALLOWED_ORIGINS` にカンマ区切りで指定します。フロントの `/api` 経由であれば同一オリジンでアクセスできます。

---

## 10. チェックリスト（一覧）

| # | 項目 | 参照 |
| --- | --- | --- |
| 1 | GCP プロジェクト作成・課金・API 有効化 | 本文 1 |
| 2 | CI 用認証（WIF 推奨 or SA キー） | 本文 2 |
| 3 | Artifact Registry リポジトリ `blog-repo` 作成 | 本文 3 |
| 4 | Cloud SQL インスタンス・DB・マイグレーション | 本文 4 |
| 5 | Secret Manager に `DATABASE_DSN`・`ADMIN_API_KEY` | 本文 5 |
| 6 | Cloud Run へ API デプロイ・サービス URL 確認 | 本文 6 |
| 7 | Cloudflare Pages リポジトリ連携・ビルド設定・環境変数 | 本文 7 |
| 8 | （OIDC 時）ワークフローで WIF 利用に変更 | 本文 8 |
| 9 | 動作確認（/health、フロント、管理画面） | 本文 9 |

---

## 11. 参考リンク（2026年3月時点）

- [Cloud Run ドキュメント](https://cloud.google.com/run/docs)
- [Cloud Run - Known issues（Reserved URL paths: 末尾 `z` のパスは使用不可）](https://cloud.google.com/run/docs/known-issues#reserved_url_paths)
- [Cloud Run - Configure container health checks](https://cloud.google.com/run/docs/configuring/healthchecks)
- [Connecting to Cloud SQL from Cloud Run](https://cloud.google.com/sql/docs/mysql/connect-instance-cloud-run)
- [Workload Identity Federation とデプロイパイプライン](https://cloud.google.com/iam/docs/workload-identity-federation-with-deployment-pipelines)
- [Configuring OpenID Connect in GCP (GitHub Docs)](https://docs.github.com/actions/deployment/security-hardening-your-deployments/configuring-openid-connect-in-google-cloud-platform)
- [Cloudflare Pages - Build configuration](https://developers.cloudflare.com/pages/configuration/build-configuration)
- [Cloudflare Pages - Monorepos](https://developers.cloudflare.com/pages/configuration/monorepos)
- [Deploy Next.js on Cloudflare Pages](https://developers.cloudflare.com/pages/framework-guides/nextjs/deploy-a-nextjs-site)
